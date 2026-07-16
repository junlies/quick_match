package matchservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/summer/quick_match/internal/checkpoint"
	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/messaging"
)

type Outbox interface {
	EnqueueMatchResult(context.Context, messaging.MatchResult) error
	EnqueueOrderStateEvent(context.Context, messaging.OrderStateEvent) error
}

type Worker struct {
	consumer         messaging.Consumer
	processor        *Processor
	outbox           Outbox
	producer         messaging.Producer
	snapshotSaver    SnapshotSaver
	snapshotInterval int64
	lastSnapshotSeq  int64
	checkpoints      CheckpointStore
	deadLetters      DeadLetterSink
}

type SnapshotSaver interface {
	Save(context.Context, matchcore.SnapshotState) error
}

type CheckpointStore interface {
	Save(context.Context, checkpoint.Record) error
}

type DeadLetterSink interface {
	Record(context.Context, messaging.Message, error) error
}

type WorkerOption func(*Worker)

func WithSnapshotSaver(saver SnapshotSaver, interval int64) WorkerOption {
	return func(worker *Worker) {
		if saver != nil && interval > 0 {
			worker.snapshotSaver = saver
			worker.snapshotInterval = interval
		}
	}
}

func WithCheckpointStore(store CheckpointStore) WorkerOption {
	return func(worker *Worker) {
		worker.checkpoints = store
	}
}

func WithDeadLetterSink(sink DeadLetterSink) WorkerOption {
	return func(worker *Worker) {
		worker.deadLetters = sink
	}
}

func NewWorker(consumer messaging.Consumer, processor *Processor, outbox Outbox, producer messaging.Producer, opts ...WorkerOption) *Worker {
	worker := &Worker{consumer: consumer, processor: processor, outbox: outbox, producer: producer}
	for _, opt := range opts {
		opt(worker)
	}
	return worker
}

func (w *Worker) Run(ctx context.Context) error {
	if w.consumer == nil {
		return fmt.Errorf("%w: consumer is nil", ErrInvalidProcessor)
	}
	if w.processor == nil {
		return fmt.Errorf("%w: processor is nil", ErrInvalidProcessor)
	}
	if w.outbox == nil {
		return fmt.Errorf("%w: outbox is nil", ErrInvalidProcessor)
	}

	return w.consumer.Consume(ctx, messaging.TopicOrders, func(ctx context.Context, message messaging.Message) error {
		command, err := decodeOrderCommand(message.Value)
		if err != nil {
			if w.deadLetters != nil {
				return w.deadLetters.Record(ctx, message, err)
			}
			return err
		}
		if command.Symbol() != w.processor.symbol {
			return nil
		}

		output, err := w.processCommand(ctx, command)
		if err != nil {
			if errors.Is(err, ErrSymbolMismatch) {
				return nil
			}
			if w.deadLetters != nil && errors.Is(err, ErrInvalidOrder) {
				return w.deadLetters.Record(ctx, message, err)
			}
			return err
		}
		for _, result := range output.Results {
			if err := w.outbox.EnqueueMatchResult(ctx, result); err != nil {
				return err
			}
		}
		for _, event := range output.OrderEvents {
			if err := w.outbox.EnqueueOrderStateEvent(ctx, event); err != nil {
				return err
			}
		}
		if err := w.maybeSaveSnapshot(ctx, output.Sequence); err != nil {
			return err
		}
		if err := w.saveCheckpoint(ctx, message, output.Sequence); err != nil {
			return err
		}
		if w.producer == nil {
			return nil
		}
		if err := PublishMatchResults(ctx, w.producer, output.Results); err != nil {
			return nil
		}
		if err := PublishOrderStateEvents(ctx, w.producer, output.OrderEvents); err != nil {
			return nil
		}

		return nil
	})
}

func (w *Worker) saveCheckpoint(ctx context.Context, message messaging.Message, sequence int64) error {
	if w.checkpoints == nil || sequence <= 0 || message.Topic == "" || message.Partition < 0 || message.Offset < 0 {
		return nil
	}
	return w.checkpoints.Save(ctx, checkpoint.Record{
		Symbol:    w.processor.symbol,
		Topic:     message.Topic,
		Partition: message.Partition,
		Offset:    message.Offset,
		Sequence:  sequence,
	})
}

func (w *Worker) maybeSaveSnapshot(ctx context.Context, sequence int64) error {
	if w.snapshotSaver == nil || w.snapshotInterval <= 0 || sequence <= 0 {
		return nil
	}
	if sequence < w.lastSnapshotSeq+w.snapshotInterval {
		return nil
	}
	state := w.processor.ExportSnapshot()
	if err := w.snapshotSaver.Save(ctx, state); err != nil {
		return err
	}
	w.lastSnapshotSeq = state.Sequence
	return nil
}

type orderCommand interface {
	Symbol() string
}

type submittedCommand struct {
	event messaging.OrderSubmitted
}

func (c submittedCommand) Symbol() string {
	return c.event.Symbol
}

type cancelCommand struct {
	event messaging.OrderCancelRequested
}

func (c cancelCommand) Symbol() string {
	return c.event.Symbol
}

type amendCommand struct {
	event messaging.OrderAmendRequested
}

func (c amendCommand) Symbol() string {
	return c.event.Symbol
}

func (w *Worker) processCommand(ctx context.Context, command orderCommand) (ProcessOutput, error) {
	switch cmd := command.(type) {
	case submittedCommand:
		return w.processor.ProcessOrder(ctx, cmd.event)
	case cancelCommand:
		return w.processor.ProcessCancel(ctx, cmd.event)
	case amendCommand:
		return w.processor.ProcessAmend(ctx, cmd.event)
	default:
		return ProcessOutput{}, fmt.Errorf("%w: unsupported order command %T", ErrInvalidOrder, command)
	}
}

func decodeOrderCommand(value any) (orderCommand, error) {
	switch payload := value.(type) {
	case messaging.OrderSubmitted:
		if !messaging.SupportedSchemaVersion(payload.SchemaVersion) {
			return nil, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, payload.SchemaVersion)
		}
		return submittedCommand{event: payload}, nil
	case messaging.OrderCancelRequested:
		if !messaging.SupportedSchemaVersion(payload.SchemaVersion) {
			return nil, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, payload.SchemaVersion)
		}
		return cancelCommand{event: payload}, nil
	case messaging.OrderAmendRequested:
		if !messaging.SupportedSchemaVersion(payload.SchemaVersion) {
			return nil, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, payload.SchemaVersion)
		}
		return amendCommand{event: payload}, nil
	case []byte:
		var envelope struct {
			EventType string
		}
		if err := json.Unmarshal(payload, &envelope); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidOrder, err)
		}
		switch envelope.EventType {
		case messaging.EventOrderSubmitted:
			var event messaging.OrderSubmitted
			if err := json.Unmarshal(payload, &event); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidOrder, err)
			}
			if !messaging.SupportedSchemaVersion(event.SchemaVersion) {
				return nil, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, event.SchemaVersion)
			}
			return submittedCommand{event: event}, nil
		case messaging.EventOrderCancelRequested:
			var event messaging.OrderCancelRequested
			if err := json.Unmarshal(payload, &event); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidOrder, err)
			}
			if !messaging.SupportedSchemaVersion(event.SchemaVersion) {
				return nil, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, event.SchemaVersion)
			}
			return cancelCommand{event: event}, nil
		case messaging.EventOrderAmendRequested:
			var event messaging.OrderAmendRequested
			if err := json.Unmarshal(payload, &event); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidOrder, err)
			}
			if !messaging.SupportedSchemaVersion(event.SchemaVersion) {
				return nil, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, event.SchemaVersion)
			}
			return amendCommand{event: event}, nil
		default:
			return nil, fmt.Errorf("%w: unsupported order event type %q", ErrInvalidOrder, envelope.EventType)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported payload type %T", ErrInvalidOrder, value)
	}
}

func decodeOrderSubmitted(value any) (messaging.OrderSubmitted, error) {
	switch payload := value.(type) {
	case messaging.OrderSubmitted:
		if !messaging.SupportedSchemaVersion(payload.SchemaVersion) {
			return messaging.OrderSubmitted{}, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, payload.SchemaVersion)
		}
		return payload, nil
	case []byte:
		var event messaging.OrderSubmitted
		if err := json.Unmarshal(payload, &event); err != nil {
			return messaging.OrderSubmitted{}, fmt.Errorf("%w: %v", ErrInvalidOrder, err)
		}
		if !messaging.SupportedSchemaVersion(event.SchemaVersion) {
			return messaging.OrderSubmitted{}, fmt.Errorf("%w: unsupported schema version %d", ErrInvalidOrder, event.SchemaVersion)
		}
		return event, nil
	default:
		return messaging.OrderSubmitted{}, fmt.Errorf("%w: unsupported payload type %T", ErrInvalidOrder, value)
	}
}
