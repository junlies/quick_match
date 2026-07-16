package matchpersist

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

var ErrInvalidMatchResult = errors.New("invalid match result")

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

func (s *Store) PersistMatchResult(ctx context.Context, result messaging.MatchResult) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if err := validateResult(result); err != nil {
		return err
	}

	createdAt := s.clock()
	if result.CreatedAtMillis > 0 {
		createdAt = time.UnixMilli(result.CreatedAtMillis)
	}
	deal := model.Deal{
		ID:           result.DealID,
		Sequence:     result.Sequence,
		Symbol:       result.Symbol,
		TakerOrderID: result.TakerOrderID,
		MakerOrderID: result.MakerOrderID,
		TakerRole:    liquidityRoleOrDefault(result.TakerLiquidityRole, "TAKER"),
		MakerRole:    liquidityRoleOrDefault(result.MakerLiquidityRole, "MAKER"),
		Price:        result.Price,
		Quantity:     result.Quantity,
		QuoteAmount:  result.QuoteAmount,
		CreatedAt:    createdAt,
	}

	return s.db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).
		Create(&deal).
		Error
}

func liquidityRoleOrDefault(role string, fallback string) string {
	if role == "" {
		return fallback
	}
	return role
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
	if result.QuoteAmount == "" {
		return fmt.Errorf("%w: quote amount is required", ErrInvalidMatchResult)
	}

	return nil
}
