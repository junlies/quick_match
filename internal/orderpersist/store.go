package orderpersist

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidOrderEvent = errors.New("invalid order event")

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

func (s *Store) PersistSubmittedOrder(ctx context.Context, event messaging.OrderSubmitted) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if err := validateEvent(event); err != nil {
		return err
	}

	createdAt := s.clock()
	if event.CreatedAtMillis > 0 {
		createdAt = time.UnixMilli(event.CreatedAtMillis)
	}
	order := model.Order{
		ID:                  event.OrderID,
		UserID:              event.UserID,
		AccountGroupID:      event.AccountGroupID,
		Symbol:              event.Symbol,
		Side:                event.Side,
		TimeInForce:         normalizedTimeInForce(event.TimeInForce),
		PostOnly:            event.PostOnly,
		SelfTradePrevention: normalizedSelfTradePrevention(event.SelfTradePrevention),
		Price:               event.Price,
		Quantity:            event.Quantity,
		RemainingQty:        event.Quantity,
		ExpiresAtMillis:     event.ExpiresAtMillis,
		Status:              string(model.OrderStatusNew),
		CreatedAt:           createdAt,
		UpdatedAt:           s.clock(),
	}

	return s.db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).
		Create(&order).
		Error
}

func validateEvent(event messaging.OrderSubmitted) error {
	if event.EventType != messaging.EventOrderSubmitted {
		return fmt.Errorf("%w: event type must be %s", ErrInvalidOrderEvent, messaging.EventOrderSubmitted)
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
	if event.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidOrderEvent)
	}
	if event.Side == "" {
		return fmt.Errorf("%w: side is required", ErrInvalidOrderEvent)
	}
	timeInForce := normalizedTimeInForce(event.TimeInForce)
	if timeInForce != "GTC" && timeInForce != "IOC" && timeInForce != "FOK" && timeInForce != "GTD" {
		return fmt.Errorf("%w: time in force must be GTC, IOC, FOK, or GTD", ErrInvalidOrderEvent)
	}
	if timeInForce == "GTD" && event.ExpiresAtMillis <= 0 {
		return fmt.Errorf("%w: GTD expiration is required", ErrInvalidOrderEvent)
	}
	stp := normalizedSelfTradePrevention(event.SelfTradePrevention)
	if stp != "CANCEL_TAKER" && stp != "CANCEL_MAKER" && stp != "CANCEL_BOTH" {
		return fmt.Errorf("%w: self trade prevention must be CANCEL_TAKER, CANCEL_MAKER, or CANCEL_BOTH", ErrInvalidOrderEvent)
	}
	if event.Price <= 0 {
		return fmt.Errorf("%w: price must be positive", ErrInvalidOrderEvent)
	}
	if event.Quantity <= 0 {
		return fmt.Errorf("%w: quantity must be positive", ErrInvalidOrderEvent)
	}

	return nil
}

func normalizedTimeInForce(timeInForce string) string {
	if timeInForce == "" {
		return "GTC"
	}

	return timeInForce
}

func normalizedSelfTradePrevention(stp string) string {
	if stp == "" {
		return "CANCEL_TAKER"
	}

	return stp
}
