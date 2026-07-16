package audit

import (
	"context"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

type Event struct {
	TraceID        string
	ActorID        string
	Action         string
	Symbol         string
	OrderID        int64
	DealID         int64
	UserID         int64
	RequestSummary string
	Result         string
	Reason         string
}

type Store struct {
	db    *gorm.DB
	clock func() time.Time
}

type StoreOption func(*Store)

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

func (s *Store) Record(ctx context.Context, event Event) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	return s.db.WithContext(ctx).Create(&model.AuditLog{
		TraceID:        event.TraceID,
		ActorID:        event.ActorID,
		Action:         event.Action,
		Symbol:         event.Symbol,
		OrderID:        event.OrderID,
		DealID:         event.DealID,
		UserID:         event.UserID,
		RequestSummary: event.RequestSummary,
		Result:         event.Result,
		Reason:         event.Reason,
		CreatedAt:      s.clock(),
	}).Error
}
