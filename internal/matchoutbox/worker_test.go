package matchoutbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
)

type fakeProducer struct {
	err      error
	messages []publishedMessage
}

type publishedMessage struct {
	topic string
	key   string
	value any
}

func (p *fakeProducer) Publish(_ context.Context, topic string, key string, value any) error {
	if p.err != nil {
		return p.err
	}
	p.messages = append(p.messages, publishedMessage{topic: topic, key: key, value: value})
	return nil
}

func TestRetryWorkerPublishesPendingOutbox(t *testing.T) {
	db := openTestDB(t)
	now := time.UnixMilli(5000)
	store := NewStore(db, WithClock(func() time.Time { return now }))
	if err := store.EnqueueMatchResult(context.Background(), validResult()); err != nil {
		t.Fatalf("EnqueueMatchResult() error = %v", err)
	}

	producer := &fakeProducer{}
	worker := NewRetryWorker(db, producer, RetryWorkerConfig{
		MaxAttempts:  5,
		RetryBackoff: time.Second,
		Now: func() time.Time {
			return now
		},
	})

	count, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("processed count = %d, want 1", count)
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	message := producer.messages[0]
	if message.topic != messaging.TopicMatchResults || message.key != messaging.MatchResultMessageKey("BTC-USDT", 9001) {
		t.Fatalf("published topic/key = %s/%s", message.topic, message.key)
	}

	var saved model.MatchResultOutbox
	if err := db.First(&saved, "deal_id = ?", 9001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Status != string(model.OutboxStatusSucceeded) || saved.Attempts != 1 || saved.LastError != "" || saved.NextRetryAt != nil {
		t.Fatalf("saved outbox = %+v, want succeeded attempt 1", saved)
	}
}

func TestRetryWorkerPublishesPendingOrderEventOutbox(t *testing.T) {
	db := openTestDB(t)
	now := time.UnixMilli(5000)
	store := NewStore(db, WithClock(func() time.Time { return now }))
	if err := store.EnqueueOrderStateEvent(context.Background(), validOrderStateEvent()); err != nil {
		t.Fatalf("EnqueueOrderStateEvent() error = %v", err)
	}

	producer := &fakeProducer{}
	worker := NewRetryWorker(db, producer, RetryWorkerConfig{
		MaxAttempts:  5,
		RetryBackoff: time.Second,
		Now: func() time.Time {
			return now
		},
	})

	count, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("processed count = %d, want 1", count)
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	message := producer.messages[0]
	if message.topic != messaging.TopicOrderEvents ||
		message.key != messaging.OrderStateEventMessageKey("BTC-USDT", 1002) {
		t.Fatalf("published topic/key = %s/%s", message.topic, message.key)
	}

	var saved model.OrderEventOutbox
	if err := db.First(&saved, "event_id = ?", "order_state:stp:1002:1001:taker").Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Status != string(model.OutboxStatusSucceeded) || saved.Attempts != 1 || saved.LastError != "" || saved.NextRetryAt != nil {
		t.Fatalf("saved outbox = %+v, want succeeded attempt 1", saved)
	}
}

func TestRetryWorkerMarksFailedPublishForRetry(t *testing.T) {
	db := openTestDB(t)
	now := time.UnixMilli(5000)
	store := NewStore(db, WithClock(func() time.Time { return now }))
	if err := store.EnqueueMatchResult(context.Background(), validResult()); err != nil {
		t.Fatalf("EnqueueMatchResult() error = %v", err)
	}

	producerErr := errors.New("kafka unavailable")
	worker := NewRetryWorker(db, &fakeProducer{err: producerErr}, RetryWorkerConfig{
		MaxAttempts:  5,
		RetryBackoff: 2 * time.Second,
		Now: func() time.Time {
			return now
		},
	})

	count, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("processed count = %d, want 1", count)
	}

	var saved model.MatchResultOutbox
	if err := db.First(&saved, "deal_id = ?", 9001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Status != string(model.OutboxStatusFailed) ||
		saved.Attempts != 1 ||
		saved.LastError != producerErr.Error() ||
		saved.NextRetryAt == nil ||
		!saved.NextRetryAt.Equal(now.Add(2*time.Second)) {
		t.Fatalf("saved outbox = %+v, want failed retry state", saved)
	}
}

func TestRetryWorkerSkipsMaxAttempts(t *testing.T) {
	db := openTestDB(t)
	now := time.UnixMilli(5000)
	if err := db.Create(&model.MatchResultOutbox{
		DealID:    9001,
		Symbol:    "BTC-USDT",
		Payload:   `{"EventType":"MATCH_RESULT","DealID":9001,"Symbol":"BTC-USDT","TakerOrderID":1002,"MakerOrderID":1001,"Price":100,"Quantity":2}`,
		Status:    string(model.OutboxStatusFailed),
		Attempts:  5,
		CreatedAt: now,
		UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	producer := &fakeProducer{}
	worker := NewRetryWorker(db, producer, RetryWorkerConfig{
		MaxAttempts:  5,
		RetryBackoff: time.Second,
		Now: func() time.Time {
			return now
		},
	})

	count, err := worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if count != 0 {
		t.Fatalf("processed count = %d, want 0", count)
	}
	if len(producer.messages) != 0 {
		t.Fatalf("published messages = %d, want 0", len(producer.messages))
	}
}
