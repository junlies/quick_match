package checkpoint

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidCheckpoint = errors.New("invalid checkpoint")

type Record struct {
	Symbol    string
	Topic     string
	Partition int
	Offset    int64
	Sequence  int64
}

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

func (s *Store) Save(ctx context.Context, record Record) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if record.Symbol == "" || record.Topic == "" || record.Partition < 0 || record.Offset < 0 || record.Sequence < 0 {
		return fmt.Errorf("%w: invalid record %+v", ErrInvalidCheckpoint, record)
	}
	now := s.clock()
	checkpoint := model.Checkpoint{
		Symbol:    record.Symbol,
		Topic:     record.Topic,
		Partition: record.Partition,
		Offset:    record.Offset,
		Sequence:  record.Sequence,
		CreatedAt: now,
		UpdatedAt: now,
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "symbol"}, {Name: "topic"}, {Name: "partition"}},
		DoUpdates: clause.Assignments(map[string]any{
			"offset":     record.Offset,
			"sequence":   record.Sequence,
			"updated_at": now,
		}),
	}).Create(&checkpoint).Error
}

func (s *Store) Load(ctx context.Context, symbol string, topic string, partition int) (Record, error) {
	if s.db == nil {
		return Record{}, model.ErrNilDB
	}
	var checkpoint model.Checkpoint
	if err := s.db.WithContext(ctx).First(&checkpoint, "symbol = ? AND topic = ? AND partition = ?", symbol, topic, partition).Error; err != nil {
		return Record{}, err
	}
	return Record{Symbol: checkpoint.Symbol, Topic: checkpoint.Topic, Partition: checkpoint.Partition, Offset: checkpoint.Offset, Sequence: checkpoint.Sequence}, nil
}
