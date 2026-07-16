package matchoutbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

type RetryWorkerConfig struct {
	MaxAttempts  int
	RetryBackoff time.Duration
	BatchSize    int
	Now          func() time.Time
}

type RetryWorker struct {
	db       *gorm.DB
	producer messaging.Producer
	config   RetryWorkerConfig
}

func NewRetryWorker(db *gorm.DB, producer messaging.Producer, config RetryWorkerConfig) *RetryWorker {
	if config.MaxAttempts <= 0 {
		config.MaxAttempts = 5
	}
	if config.RetryBackoff <= 0 {
		config.RetryBackoff = 100 * time.Millisecond
	}
	if config.BatchSize <= 0 {
		config.BatchSize = 100
	}
	if config.Now == nil {
		config.Now = time.Now
	}

	return &RetryWorker{db: db, producer: producer, config: config}
}

func (w *RetryWorker) RunOnce(ctx context.Context) (int, error) {
	if w.db == nil {
		return 0, model.ErrNilDB
	}
	if w.producer == nil {
		return 0, fmt.Errorf("%w: producer is nil", ErrProducer)
	}

	now := w.config.Now()
	var outboxes []model.MatchResultOutbox
	if err := w.db.WithContext(ctx).
		Scopes(model.ScopeRetryableOutbox(now, w.config.MaxAttempts)).
		Limit(w.config.BatchSize).
		Find(&outboxes).
		Error; err != nil {
		return 0, err
	}

	for _, outbox := range outboxes {
		if err := w.processMatchResultOutbox(ctx, outbox); err != nil {
			return 0, err
		}
	}

	remaining := w.config.BatchSize - len(outboxes)
	if remaining <= 0 {
		return len(outboxes), nil
	}
	var orderOutboxes []model.OrderEventOutbox
	if err := w.db.WithContext(ctx).
		Scopes(model.ScopeRetryableOrderEventOutbox(now, w.config.MaxAttempts)).
		Limit(remaining).
		Find(&orderOutboxes).
		Error; err != nil {
		return 0, err
	}
	for _, outbox := range orderOutboxes {
		if err := w.processOrderEventOutbox(ctx, outbox); err != nil {
			return 0, err
		}
	}

	return len(outboxes) + len(orderOutboxes), nil
}

func (w *RetryWorker) processMatchResultOutbox(ctx context.Context, outbox model.MatchResultOutbox) error {
	now := w.config.Now()
	if err := w.updateMatchResultOutbox(outbox.ID, map[string]any{
		"status":     string(model.OutboxStatusProcessing),
		"updated_at": now,
	}); err != nil {
		return err
	}

	var result messaging.MatchResult
	if err := json.Unmarshal([]byte(outbox.Payload), &result); err != nil {
		return w.markMatchResultFailed(outbox, err)
	}

	key := messaging.MatchResultMessageKey(result.Symbol, result.DealID)
	if err := w.producer.Publish(ctx, messaging.TopicMatchResults, key, result); err != nil {
		return w.markMatchResultFailed(outbox, err)
	}

	return w.updateMatchResultOutbox(outbox.ID, map[string]any{
		"status":        string(model.OutboxStatusSucceeded),
		"attempts":      outbox.Attempts + 1,
		"next_retry_at": nil,
		"last_error":    "",
		"updated_at":    w.config.Now(),
	})
}

func (w *RetryWorker) processOrderEventOutbox(ctx context.Context, outbox model.OrderEventOutbox) error {
	now := w.config.Now()
	if err := w.updateOrderEventOutbox(outbox.ID, map[string]any{
		"status":     string(model.OutboxStatusProcessing),
		"updated_at": now,
	}); err != nil {
		return err
	}

	var event messaging.OrderStateEvent
	if err := json.Unmarshal([]byte(outbox.Payload), &event); err != nil {
		return w.markOrderEventFailed(outbox, err)
	}

	key := messaging.OrderStateEventMessageKey(event.Symbol, event.OrderID)
	if err := w.producer.Publish(ctx, messaging.TopicOrderEvents, key, event); err != nil {
		return w.markOrderEventFailed(outbox, err)
	}

	return w.updateOrderEventOutbox(outbox.ID, map[string]any{
		"status":        string(model.OutboxStatusSucceeded),
		"attempts":      outbox.Attempts + 1,
		"next_retry_at": nil,
		"last_error":    "",
		"updated_at":    w.config.Now(),
	})
}

func (w *RetryWorker) markMatchResultFailed(outbox model.MatchResultOutbox, cause error) error {
	nextRetryAt := w.config.Now().Add(w.config.RetryBackoff)
	return w.updateMatchResultOutbox(outbox.ID, map[string]any{
		"status":        string(model.OutboxStatusFailed),
		"attempts":      outbox.Attempts + 1,
		"next_retry_at": &nextRetryAt,
		"last_error":    cause.Error(),
		"updated_at":    w.config.Now(),
	})
}

func (w *RetryWorker) markOrderEventFailed(outbox model.OrderEventOutbox, cause error) error {
	nextRetryAt := w.config.Now().Add(w.config.RetryBackoff)
	return w.updateOrderEventOutbox(outbox.ID, map[string]any{
		"status":        string(model.OutboxStatusFailed),
		"attempts":      outbox.Attempts + 1,
		"next_retry_at": &nextRetryAt,
		"last_error":    cause.Error(),
		"updated_at":    w.config.Now(),
	})
}

func (w *RetryWorker) updateMatchResultOutbox(id uint, values map[string]any) error {
	return w.db.Model(&model.MatchResultOutbox{}).
		Where("id = ?", id).
		Updates(values).
		Error
}

func (w *RetryWorker) updateOrderEventOutbox(id uint, values map[string]any) error {
	return w.db.Model(&model.OrderEventOutbox{}).
		Where("id = ?", id).
		Updates(values).
		Error
}
