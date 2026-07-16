package leader

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidLease = errors.New("invalid lease")
	ErrLeaseHeld    = errors.New("lease held by another instance")
	ErrLeaseLost    = errors.New("lease lost")
)

type StoreOption func(*Store)

type Store struct {
	db    *gorm.DB
	clock func() time.Time
}

func NewStore(db *gorm.DB, opts ...StoreOption) *Store {
	store := &Store{db: db, clock: time.Now}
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

func (s *Store) Acquire(ctx context.Context, symbol string, owner string, ttl time.Duration) (model.SymbolAssignment, error) {
	if s.db == nil {
		return model.SymbolAssignment{}, model.ErrNilDB
	}
	if symbol == "" || owner == "" || ttl <= 0 {
		return model.SymbolAssignment{}, fmt.Errorf("%w: symbol owner and ttl are required", ErrInvalidLease)
	}
	now := s.clock()
	leaseUntil := now.Add(ttl)
	var assignment model.SymbolAssignment
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&assignment, "symbol = ?", symbol).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			assignment = model.SymbolAssignment{Symbol: symbol, OwnerInstance: owner, LeaseUntil: leaseUntil, Version: 1, CreatedAt: now, UpdatedAt: now}
			return tx.Create(&assignment).Error
		}
		if err != nil {
			return err
		}
		if assignment.OwnerInstance != owner && assignment.LeaseUntil.After(now) {
			return ErrLeaseHeld
		}
		assignment.OwnerInstance = owner
		assignment.LeaseUntil = leaseUntil
		assignment.Version++
		assignment.UpdatedAt = now
		return tx.Save(&assignment).Error
	})
	return assignment, err
}

func (s *Store) Renew(ctx context.Context, symbol string, owner string, ttl time.Duration) (model.SymbolAssignment, error) {
	if s.db == nil {
		return model.SymbolAssignment{}, model.ErrNilDB
	}
	if symbol == "" || owner == "" || ttl <= 0 {
		return model.SymbolAssignment{}, fmt.Errorf("%w: symbol owner and ttl are required", ErrInvalidLease)
	}
	now := s.clock()
	var assignment model.SymbolAssignment
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&assignment, "symbol = ?", symbol).Error; err != nil {
			return err
		}
		if assignment.OwnerInstance != owner || assignment.LeaseUntil.Before(now) {
			return ErrLeaseLost
		}
		assignment.LeaseUntil = now.Add(ttl)
		assignment.Version++
		assignment.UpdatedAt = now
		return tx.Save(&assignment).Error
	})
	return assignment, err
}
