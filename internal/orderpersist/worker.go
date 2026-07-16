package orderpersist

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
)

type persister interface {
	PersistSubmittedOrder(context.Context, messaging.OrderSubmitted) error
}

type Worker struct {
	consumer messaging.Consumer
	store    persister
}

func NewWorker(consumer messaging.Consumer, store persister) *Worker {
	return &Worker{consumer: consumer, store: store}
}

func (w *Worker) Run(ctx context.Context) error {
	if w.consumer == nil {
		return fmt.Errorf("%w: consumer is nil", ErrInvalidOrderEvent)
	}
	if w.store == nil {
		return fmt.Errorf("%w: store is nil", ErrInvalidOrderEvent)
	}

	return w.consumer.Consume(ctx, messaging.TopicOrders, func(ctx context.Context, message messaging.Message) error {
		event, err := decodeOrderSubmitted(message.Value)
		if err != nil {
			return err
		}
		return w.store.PersistSubmittedOrder(ctx, event)
	})
}

func decodeOrderSubmitted(value any) (messaging.OrderSubmitted, error) {
	switch payload := value.(type) {
	case messaging.OrderSubmitted:
		return payload, nil
	case []byte:
		var event messaging.OrderSubmitted
		if err := json.Unmarshal(payload, &event); err != nil {
			return messaging.OrderSubmitted{}, fmt.Errorf("%w: %v", ErrInvalidOrderEvent, err)
		}
		return event, nil
	default:
		return messaging.OrderSubmitted{}, fmt.Errorf("%w: unsupported payload type %T", ErrInvalidOrderEvent, value)
	}
}
