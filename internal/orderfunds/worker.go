package orderfunds

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
)

type OrderReleaser interface {
	ReleaseOrder(context.Context, int64, string) error
}

type ReleaseWorker struct {
	consumer messaging.Consumer
	releaser OrderReleaser
}

func NewReleaseWorker(consumer messaging.Consumer, releaser OrderReleaser) *ReleaseWorker {
	return &ReleaseWorker{consumer: consumer, releaser: releaser}
}

func (w *ReleaseWorker) Run(ctx context.Context) error {
	if w.consumer == nil {
		return fmt.Errorf("order funds release consumer is nil")
	}
	if w.releaser == nil {
		return fmt.Errorf("order funds releaser is nil")
	}

	return w.consumer.Consume(ctx, messaging.TopicOrderEvents, func(ctx context.Context, message messaging.Message) error {
		event, err := decodeOrderStateEvent(message.Value)
		if err != nil {
			return err
		}
		if !releasesFunds(event.Status) {
			return nil
		}
		return w.releaser.ReleaseOrder(ctx, event.OrderID, event.Reason)
	})
}

func releasesFunds(status string) bool {
	switch model.OrderStatus(status) {
	case model.OrderStatusCanceled, model.OrderStatusExpired, model.OrderStatusRejected:
		return true
	default:
		return false
	}
}

func decodeOrderStateEvent(value any) (messaging.OrderStateEvent, error) {
	switch payload := value.(type) {
	case messaging.OrderStateEvent:
		return payload, nil
	case []byte:
		var event messaging.OrderStateEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			return messaging.OrderStateEvent{}, err
		}
		return event, nil
	default:
		return messaging.OrderStateEvent{}, fmt.Errorf("unsupported order state event payload type %T", value)
	}
}
