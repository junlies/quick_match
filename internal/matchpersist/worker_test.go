package matchpersist

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
)

type fakeConsumer struct {
	message messaging.Message
	err     error
	topic   string
}

func (c *fakeConsumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	c.topic = topic
	if c.err != nil {
		return c.err
	}
	return handler(ctx, c.message)
}

func TestWorkerConsumesMatchResult(t *testing.T) {
	db := openTestDB(t)
	result := validResult()
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	consumer := &fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicMatchResults,
		Key:   messaging.MatchResultMessageKey(result.Symbol, result.DealID),
		Value: payload,
	}}
	worker := NewWorker(consumer, NewStore(db))

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if consumer.topic != messaging.TopicMatchResults {
		t.Fatalf("topic = %s, want %s", consumer.topic, messaging.TopicMatchResults)
	}

	var saved model.Deal
	if err := db.First(&saved, "id = ?", result.DealID).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Symbol != result.Symbol || saved.Price != result.Price || saved.Quantity != result.Quantity {
		t.Fatalf("saved deal = %+v", saved)
	}
}

func TestWorkerPropagatesConsumerError(t *testing.T) {
	consumerErr := errors.New("consumer failed")
	worker := NewWorker(&fakeConsumer{err: consumerErr}, NewStore(openTestDB(t)))

	err := worker.Run(context.Background())
	if !errors.Is(err, consumerErr) {
		t.Fatalf("Run() error = %v, want consumer error", err)
	}
}

func TestWorkerRejectsInvalidPayload(t *testing.T) {
	worker := NewWorker(&fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicMatchResults,
		Key:   "bad",
		Value: []byte(`not-json`),
	}}, NewStore(openTestDB(t)))

	err := worker.Run(context.Background())
	if !errors.Is(err, ErrInvalidMatchResult) {
		t.Fatalf("Run() error = %v, want ErrInvalidMatchResult", err)
	}
}
