package orderpersist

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

func TestWorkerConsumesOrderSubmitted(t *testing.T) {
	db := openTestDB(t)
	event := validEvent()
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	consumer := &fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicOrders,
		Key:   messaging.OrderMessageKey("BTC-USDT"),
		Value: payload,
	}}
	worker := NewWorker(consumer, NewStore(db))

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if consumer.topic != messaging.TopicOrders {
		t.Fatalf("topic = %s, want %s", consumer.topic, messaging.TopicOrders)
	}

	var saved model.Order
	if err := db.First(&saved, "id = ?", event.OrderID).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Symbol != event.Symbol || saved.Price != event.Price || saved.Quantity != event.Quantity {
		t.Fatalf("saved order = %+v", saved)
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
		Topic: messaging.TopicOrders,
		Key:   "bad",
		Value: []byte(`not-json`),
	}}, NewStore(openTestDB(t)))

	err := worker.Run(context.Background())
	if !errors.Is(err, ErrInvalidOrderEvent) {
		t.Fatalf("Run() error = %v, want ErrInvalidOrderEvent", err)
	}
}
