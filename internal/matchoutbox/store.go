package matchoutbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidMatchResult = errors.New("invalid match result")
	ErrInvalidOrderEvent  = errors.New("invalid order event")
	ErrProducer           = errors.New("producer error")
)

type StoreOption func(*Store)

type Store struct {
	db    *gorm.DB
	clock func() time.Time
}

func NewStore(db *gorm.DB, opts ...StoreOption) *Store {
	store := &Store{
		db:    db,
		clock: time.Now,
	}
	for _, opt := range opts {
		opt(store)
	}
	return store
}

func WithClock(clock func() time.Time) StoreOption {
	return func(store *Store) {
		if clock != nil {
			store.clock = clock
		}
	}
}

func (s *Store) EnqueueMatchResult(ctx context.Context, result messaging.MatchResult) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if err := validateResult(result); err != nil {
		return err
	}

	payload, err := json.Marshal(result)
	if err != nil {
		return err
	}
	now := s.clock()
	outbox := model.MatchResultOutbox{
		DealID:    result.DealID,
		Sequence:  result.Sequence,
		Symbol:    result.Symbol,
		Payload:   string(payload),
		Status:    string(model.OutboxStatusPending),
		Attempts:  0,
		CreatedAt: now,
		UpdatedAt: now,
	}

	return s.db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "deal_id"}}, DoNothing: true}).
		Create(&outbox).
		Error
}

func (s *Store) EnqueueOrderStateEvent(ctx context.Context, event messaging.OrderStateEvent) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if err := validateOrderStateEvent(event); err != nil {
		return err
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	now := s.clock()
	if event.CreatedAtMillis > 0 {
		now = time.UnixMilli(event.CreatedAtMillis)
	}
	stateEvent := model.OrderStateEvent{
		EventID:             event.EventID,
		EventType:           event.EventType,
		Sequence:            event.Sequence,
		Symbol:              event.Symbol,
		OrderID:             event.OrderID,
		UserID:              event.UserID,
		AccountGroupID:      event.AccountGroupID,
		CounterOrderID:      event.CounterOrderID,
		Status:              event.Status,
		Reason:              event.Reason,
		SelfTradePrevention: event.SelfTradePrevention,
		Payload:             string(payload),
		CreatedAt:           now,
	}
	outbox := model.OrderEventOutbox{
		EventID:   event.EventID,
		Sequence:  event.Sequence,
		Symbol:    event.Symbol,
		Payload:   string(payload),
		Status:    string(model.OutboxStatusPending),
		Attempts:  0,
		CreatedAt: now,
		UpdatedAt: now,
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.
			Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).
			Create(&stateEvent).
			Error; err != nil {
			return err
		}
		return tx.
			Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).
			Create(&outbox).
			Error
	})
}

func validateResult(result messaging.MatchResult) error {
	if result.EventType != messaging.EventMatchResult {
		return fmt.Errorf("%w: event type must be %s", ErrInvalidMatchResult, messaging.EventMatchResult)
	}
	if result.DealID <= 0 {
		return fmt.Errorf("%w: deal id must be positive", ErrInvalidMatchResult)
	}
	if result.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidMatchResult)
	}
	if result.TakerOrderID <= 0 {
		return fmt.Errorf("%w: taker order id must be positive", ErrInvalidMatchResult)
	}
	if result.MakerOrderID <= 0 {
		return fmt.Errorf("%w: maker order id must be positive", ErrInvalidMatchResult)
	}
	if result.Price <= 0 {
		return fmt.Errorf("%w: price must be positive", ErrInvalidMatchResult)
	}
	if result.Quantity <= 0 {
		return fmt.Errorf("%w: quantity must be positive", ErrInvalidMatchResult)
	}

	return nil
}

func validateOrderStateEvent(event messaging.OrderStateEvent) error {
	if event.EventType != messaging.EventOrderStateChanged {
		return fmt.Errorf("%w: event type must be %s", ErrInvalidOrderEvent, messaging.EventOrderStateChanged)
	}
	if event.EventID == "" {
		return fmt.Errorf("%w: event id is required", ErrInvalidOrderEvent)
	}
	if event.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidOrderEvent)
	}
	if event.OrderID <= 0 {
		return fmt.Errorf("%w: order id must be positive", ErrInvalidOrderEvent)
	}
	if event.UserID <= 0 {
		return fmt.Errorf("%w: user id must be positive", ErrInvalidOrderEvent)
	}
	if event.AccountGroupID < 0 {
		return fmt.Errorf("%w: account group id must not be negative", ErrInvalidOrderEvent)
	}
	if event.CounterOrderID < 0 {
		return fmt.Errorf("%w: counter order id must not be negative", ErrInvalidOrderEvent)
	}
	if event.Status == "" {
		return fmt.Errorf("%w: status is required", ErrInvalidOrderEvent)
	}
	if event.Reason == "" {
		return fmt.Errorf("%w: reason is required", ErrInvalidOrderEvent)
	}

	return nil
}
