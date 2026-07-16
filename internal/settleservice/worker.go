package settleservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/settle"
)

var ErrInvalidMatchResult = errors.New("invalid match result")

type Applier interface {
	ApplyPlan(context.Context, settle.Plan) error
}

type Worker struct {
	consumer  messaging.Consumer
	processor *Processor
	applier   Applier
}

func NewWorker(consumer messaging.Consumer, processor *Processor, applier Applier) *Worker {
	return &Worker{consumer: consumer, processor: processor, applier: applier}
}

func (w *Worker) Run(ctx context.Context) error {
	if w.consumer == nil {
		return fmt.Errorf("%w: consumer is nil", ErrInvalidProcessor)
	}
	if w.processor == nil {
		return fmt.Errorf("%w: processor is nil", ErrInvalidProcessor)
	}
	if w.applier == nil {
		return fmt.Errorf("%w: applier is nil", ErrInvalidProcessor)
	}

	return w.consumer.Consume(ctx, messaging.TopicMatchResults, func(ctx context.Context, message messaging.Message) error {
		result, err := decodeMatchResult(message.Value)
		if err != nil {
			return err
		}
		plan, err := w.processor.ProcessMatchResult(ctx, result)
		if err != nil {
			if errors.Is(err, ErrSymbolMismatch) {
				return nil
			}
			return err
		}
		return w.applier.ApplyPlan(ctx, plan)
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
