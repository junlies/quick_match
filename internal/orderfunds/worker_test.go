package orderfunds

import (
	"context"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
)

type releaseConsumer struct {
	message messaging.Message
}

type fakeReleaser struct {
	calls []releaseCall
}

type releaseCall struct {
	orderID int64
	reason  string
}

func (c releaseConsumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	return handler(ctx, c.message)
}

func (r *fakeReleaser) ReleaseOrder(_ context.Context, orderID int64, reason string) error {
	r.calls = append(r.calls, releaseCall{orderID: orderID, reason: reason})
	return nil
}

func TestReleaseWorkerReleasesCanceledExpiredAndRejectedOrders(t *testing.T) {
	for _, status := range []model.OrderStatus{model.OrderStatusCanceled, model.OrderStatusExpired, model.OrderStatusRejected} {
		t.Run(string(status), func(t *testing.T) {
			releaser := &fakeReleaser{}
			worker := NewReleaseWorker(releaseConsumer{message: messaging.Message{
				Topic: messaging.TopicOrderEvents,
				Key:   "k",
				Value: messaging.OrderStateEvent{EventType: messaging.EventOrderStateChanged, OrderID: 1001, Status: string(status), Reason: "state_change"},
			}}, releaser)

			if err := worker.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if len(releaser.calls) != 1 || releaser.calls[0].orderID != 1001 || releaser.calls[0].reason != "state_change" {
				t.Fatalf("release calls = %+v", releaser.calls)
			}
		})
	}
}

func TestReleaseWorkerIgnoresOpenOrders(t *testing.T) {
	releaser := &fakeReleaser{}
	worker := NewReleaseWorker(releaseConsumer{message: messaging.Message{
		Topic: messaging.TopicOrderEvents,
		Key:   "k",
		Value: messaging.OrderStateEvent{EventType: messaging.EventOrderStateChanged, OrderID: 1001, Status: string(model.OrderStatusNew), Reason: "new"},
	}}, releaser)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(releaser.calls) != 0 {
		t.Fatalf("release calls = %+v, want none", releaser.calls)
	}
}
