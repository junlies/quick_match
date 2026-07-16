package matchpersist

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
)

type persister interface {
	PersistMatchResult(context.Context, messaging.MatchResult) error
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
		return fmt.Errorf("%w: consumer is nil", ErrInvalidMatchResult)
	}
	if w.store == nil {
		return fmt.Errorf("%w: store is nil", ErrInvalidMatchResult)
	}

	return w.consumer.Consume(ctx, messaging.TopicMatchResults, func(ctx context.Context, message messaging.Message) error {
		result, err := decodeMatchResult(message.Value)
		if err != nil {
			return err
		}
		return w.store.PersistMatchResult(ctx, result)
	})
}

func decodeMatchResult(value any) (messaging.MatchResult, error) {
	switch payload := value.(type) {
	case messaging.MatchResult:
		return payload, nil
	case []byte:
		var result messaging.MatchResult
		if err := json.Unmarshal(payload, &result); err != nil {
			return messaging.MatchResult{}, fmt.Errorf("%w: %v", ErrInvalidMatchResult, err)
		}
		return result, nil
	default:
		return messaging.MatchResult{}, fmt.Errorf("%w: unsupported payload type %T", ErrInvalidMatchResult, value)
	}
}
