package deadletter

import (
	"context"
	"encoding/json"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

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

func (s *Store) Record(ctx context.Context, message messaging.Message, cause error) error {
	if s.db == nil {
		return model.ErrNilDB
	}
	payload := payloadText(message.Value)
	return s.db.WithContext(ctx).Create(&model.DeadLetter{
		Topic:     message.Topic,
		Partition: message.Partition,
		Offset:    message.Offset,
		Key:       message.Key,
		Payload:   payload,
		Error:     cause.Error(),
		CreatedAt: s.clock(),
	}).Error
}

func payloadText(value any) string {
	switch payload := value.(type) {
	case []byte:
		return string(payload)
	case string:
		return payload
	default:
		encoded, err := json.Marshal(payload)
		if err != nil {
			return ""
		}
		return string(encoded)
	}
}
