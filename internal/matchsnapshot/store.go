package matchsnapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

var (
	ErrInvalidSnapshot  = errors.New("invalid order book snapshot")
	ErrChecksumMismatch = errors.New("snapshot checksum mismatch")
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

func (s *Store) Save(ctx context.Context, state matchcore.SnapshotState) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	if state.Symbol == "" {
		return fmt.Errorf("%w: symbol is required", ErrInvalidSnapshot)
	}
	payload, err := json.Marshal(state)
	if err != nil {
		return err
	}
	snapshot := model.OrderBookSnapshot{
		Symbol:    state.Symbol,
		Sequence:  state.Sequence,
		Checksum:  checksum(payload),
		Payload:   string(payload),
		CreatedAt: s.clock(),
	}
	return s.db.WithContext(ctx).Create(&snapshot).Error
}

func (s *Store) LoadLatest(ctx context.Context, symbol string) (matchcore.SnapshotState, error) {
	if s.db == nil {
		return matchcore.SnapshotState{}, model.ErrNilDB
	}
	if symbol == "" {
		return matchcore.SnapshotState{}, fmt.Errorf("%w: symbol is required", ErrInvalidSnapshot)
	}
	var snapshot model.OrderBookSnapshot
	if err := s.db.WithContext(ctx).
		Where("symbol = ?", symbol).
		Order("sequence DESC").
		Order("id DESC").
		First(&snapshot).Error; err != nil {
		return matchcore.SnapshotState{}, err
	}
	payload := []byte(snapshot.Payload)
	if checksum(payload) != snapshot.Checksum {
		return matchcore.SnapshotState{}, ErrChecksumMismatch
	}
	var state matchcore.SnapshotState
	if err := json.Unmarshal(payload, &state); err != nil {
		return matchcore.SnapshotState{}, err
	}
	return state, nil
}

func checksum(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
