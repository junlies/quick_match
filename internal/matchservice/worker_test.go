package matchservice

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/checkpoint"
	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/messaging"
)

type fakeConsumer struct {
	message messaging.Message
	err     error
	topic   string
}

type fakeOutbox struct {
	err         error
	results     []messaging.MatchResult
	orderEvents []messaging.OrderStateEvent
}

type fakeSnapshotSaver struct {
	states []matchcore.SnapshotState
	err    error
}

type fakeCheckpointStore struct {
	records []checkpoint.Record
	err     error
}

type fakeDeadLetterSink struct {
	messages []messaging.Message
	errs     []error
}

func (c *fakeConsumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	c.topic = topic
	if c.err != nil {
		return c.err
	}
	return handler(ctx, c.message)
}

func (o *fakeOutbox) EnqueueMatchResult(_ context.Context, result messaging.MatchResult) error {
	if o.err != nil {
		return o.err
	}
	o.results = append(o.results, result)
	return nil
}

func (o *fakeOutbox) EnqueueOrderStateEvent(_ context.Context, event messaging.OrderStateEvent) error {
	if o.err != nil {
		return o.err
	}
	o.orderEvents = append(o.orderEvents, event)
	return nil
}

func (s *fakeSnapshotSaver) Save(_ context.Context, state matchcore.SnapshotState) error {
	if s.err != nil {
		return s.err
	}
	s.states = append(s.states, state)
	return nil
}

func (s *fakeCheckpointStore) Save(_ context.Context, record checkpoint.Record) error {
	if s.err != nil {
		return s.err
	}
	s.records = append(s.records, record)
	return nil
}

func (s *fakeDeadLetterSink) Record(_ context.Context, message messaging.Message, err error) error {
	s.messages = append(s.messages, message)
	s.errs = append(s.errs, err)
	return nil
}

func TestWorkerConsumesOrdersAndPublishesResults(t *testing.T) {
	processor := newTestProcessor(t)
	producer := &fakeProducer{}
	outbox := &fakeOutbox{}
	worker := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, outbox, producer)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("maker Run() error = %v", err)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.Side = string(matchcore.SideBuy)
	worker.consumer = &fakeConsumer{message: orderMessage(taker)}
	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("taker Run() error = %v", err)
	}

	if len(outbox.results) != 1 {
		t.Fatalf("outbox results = %d, want 1", len(outbox.results))
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	if producer.messages[0].topic != messaging.TopicMatchResults {
		t.Fatalf("published topic = %s, want %s", producer.messages[0].topic, messaging.TopicMatchResults)
	}
}

func TestWorkerSavesSnapshotAtSequenceInterval(t *testing.T) {
	processor := newTestProcessor(t)
	saver := &fakeSnapshotSaver{}
	worker := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, &fakeOutbox{}, nil, WithSnapshotSaver(saver, 1))

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(saver.states) != 1 {
		t.Fatalf("snapshots = %d, want 1", len(saver.states))
	}
	if saver.states[0].Symbol != "BTC-USDT" || saver.states[0].Sequence == 0 || len(saver.states[0].Asks) != 1 {
		t.Fatalf("snapshot = %+v", saver.states[0])
	}
}

func TestWorkerSavesCheckpointAfterOutbox(t *testing.T) {
	processor := newTestProcessor(t)
	checkpoints := &fakeCheckpointStore{}
	worker := NewWorker(&fakeConsumer{message: messaging.Message{
		Topic:     messaging.TopicOrders,
		Key:       "k",
		Partition: 2,
		Offset:    99,
		Value:     validOrderEvent(),
	}}, processor, &fakeOutbox{}, nil, WithCheckpointStore(checkpoints))

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(checkpoints.records) != 1 {
		t.Fatalf("checkpoints = %+v, want 1", checkpoints.records)
	}
	record := checkpoints.records[0]
	if record.Symbol != "BTC-USDT" || record.Topic != messaging.TopicOrders || record.Partition != 2 || record.Offset != 99 || record.Sequence == 0 {
		t.Fatalf("checkpoint = %+v", record)
	}
}

func TestWorkerSendsBadMessageToDeadLetter(t *testing.T) {
	sink := &fakeDeadLetterSink{}
	worker := NewWorker(&fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicOrders,
		Key:   "bad",
		Value: []byte(`{"EventType":"ORDER_SUBMITTED","SchemaVersion":99}`),
	}}, newTestProcessor(t), &fakeOutbox{}, nil, WithDeadLetterSink(sink))

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(sink.messages) != 1 || sink.messages[0].Key != "bad" || len(sink.errs) != 1 {
		t.Fatalf("dead letters = %+v errors=%+v", sink.messages, sink.errs)
	}
}

func TestWorkerSkipsSnapshotBeforeInterval(t *testing.T) {
	processor := newTestProcessor(t)
	saver := &fakeSnapshotSaver{}
	worker := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, &fakeOutbox{}, nil, WithSnapshotSaver(saver, 10))

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(saver.states) != 0 {
		t.Fatalf("snapshots = %+v, want none", saver.states)
	}
}

func TestWorkerPersistsAndPublishesSTPOrderEvents(t *testing.T) {
	processor := newTestProcessor(t)
	outbox := &fakeOutbox{}
	producer := &fakeProducer{}

	maker := validOrderEvent()
	maker.UserID = 42
	if err := NewWorker(&fakeConsumer{message: orderMessage(maker)}, processor, outbox, producer).Run(context.Background()); err != nil {
		t.Fatalf("maker Run() error = %v", err)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.UserID = 42
	taker.Side = string(matchcore.SideBuy)
	taker.SelfTradePrevention = string(matchcore.SelfTradePreventionCancelTaker)
	worker := NewWorker(&fakeConsumer{message: orderMessage(taker)}, processor, outbox, producer)
	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("taker Run() error = %v", err)
	}

	if len(outbox.orderEvents) != 1 {
		t.Fatalf("order events = %d, want 1", len(outbox.orderEvents))
	}
	event := outbox.orderEvents[0]
	if event.EventType != messaging.EventOrderStateChanged ||
		event.OrderID != 1002 ||
		event.CounterOrderID != 1001 ||
		event.Status != string(matchcore.OrderStatusCanceled) ||
		event.Reason != matchcore.RejectReasonSelfTradePrevention {
		t.Fatalf("order event = %+v", event)
	}
	if len(producer.messages) != 1 || producer.messages[0].topic != messaging.TopicOrderEvents {
		t.Fatalf("published messages = %+v, want one order event", producer.messages)
	}
}

func TestWorkerConsumesCancelRequests(t *testing.T) {
	processor := newTestProcessor(t)
	outbox := &fakeOutbox{}
	producer := &fakeProducer{}
	if err := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, outbox, producer).Run(context.Background()); err != nil {
		t.Fatalf("maker Run() error = %v", err)
	}

	cancel := messaging.OrderCancelRequested{EventID: "cancel:1001", EventType: messaging.EventOrderCancelRequested, OrderID: 1001, UserID: 42, Symbol: "BTC-USDT"}
	if err := NewWorker(&fakeConsumer{message: commandMessage(cancel)}, processor, outbox, producer).Run(context.Background()); err != nil {
		t.Fatalf("cancel Run() error = %v", err)
	}
	if len(outbox.orderEvents) != 1 || outbox.orderEvents[0].Status != string(matchcore.OrderStatusCanceled) {
		t.Fatalf("order events = %+v, want canceled event", outbox.orderEvents)
	}
}

func TestWorkerConsumesAmendRequests(t *testing.T) {
	processor := newTestProcessor(t)
	outbox := &fakeOutbox{}
	producer := &fakeProducer{}
	if err := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, outbox, producer).Run(context.Background()); err != nil {
		t.Fatalf("maker Run() error = %v", err)
	}

	amend := messaging.OrderAmendRequested{EventID: "amend:1001", EventType: messaging.EventOrderAmendRequested, OrderID: 1001, UserID: 42, Symbol: "BTC-USDT", Price: 101, Quantity: 2}
	if err := NewWorker(&fakeConsumer{message: commandMessage(amend)}, processor, outbox, producer).Run(context.Background()); err != nil {
		t.Fatalf("amend Run() error = %v", err)
	}
	if len(outbox.orderEvents) != 1 || outbox.orderEvents[0].Reason != "amend_requested" {
		t.Fatalf("order events = %+v, want amend event", outbox.orderEvents)
	}
}

func TestWorkerPublishFailureReliesOnOutboxRetry(t *testing.T) {
	processor := newTestProcessor(t)
	outbox := &fakeOutbox{}
	if err := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, outbox, &fakeProducer{}).Run(context.Background()); err != nil {
		t.Fatalf("maker Run() error = %v", err)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.Side = string(matchcore.SideBuy)
	worker := NewWorker(
		&fakeConsumer{message: orderMessage(taker)},
		processor,
		outbox,
		&fakeProducer{err: errors.New("kafka unavailable")},
	)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v, want nil because outbox can retry publish", err)
	}
	if len(outbox.results) != 1 {
		t.Fatalf("outbox results = %d, want 1", len(outbox.results))
	}
}

func TestWorkerReturnsOutboxError(t *testing.T) {
	processor := newTestProcessor(t)
	if err := NewWorker(&fakeConsumer{message: orderMessage(validOrderEvent())}, processor, &fakeOutbox{}, &fakeProducer{}).Run(context.Background()); err != nil {
		t.Fatalf("maker Run() error = %v", err)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.Side = string(matchcore.SideBuy)
	outboxErr := errors.New("db unavailable")
	worker := NewWorker(&fakeConsumer{message: orderMessage(taker)}, processor, &fakeOutbox{err: outboxErr}, &fakeProducer{})

	err := worker.Run(context.Background())
	if !errors.Is(err, outboxErr) {
		t.Fatalf("Run() error = %v, want outbox error", err)
	}
}

func TestWorkerSkipsOtherSymbols(t *testing.T) {
	processor := newTestProcessor(t)
	other := validOrderEvent()
	other.Symbol = "ETH-USDT"
	outbox := &fakeOutbox{}
	producer := &fakeProducer{}
	worker := NewWorker(&fakeConsumer{message: orderMessage(other)}, processor, outbox, producer)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(outbox.results) != 0 || len(producer.messages) != 0 {
		t.Fatalf("outbox/published = %d/%d, want none", len(outbox.results), len(producer.messages))
	}
}

func orderMessage(event messaging.OrderSubmitted) messaging.Message {
	return commandMessage(event)
}

func commandMessage(command any) messaging.Message {
	payload, err := json.Marshal(command)
	if err != nil {
		panic(err)
	}
	return messaging.Message{
		Topic: messaging.TopicOrders,
		Key:   "key",
		Value: payload,
	}
}
