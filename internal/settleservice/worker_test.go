package settleservice

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/settle"
)

type fakeConsumer struct {
	message messaging.Message
	err     error
	topic   string
}

type fakeApplier struct {
	err   error
	plans []settle.Plan
}

func (c *fakeConsumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	c.topic = topic
	if c.err != nil {
		return c.err
	}
	return handler(ctx, c.message)
}

func (a *fakeApplier) ApplyPlan(_ context.Context, plan settle.Plan) error {
	if a.err != nil {
		return a.err
	}
	a.plans = append(a.plans, plan)
	return nil
}

func TestWorkerConsumesMatchResultAndAppliesPlan(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	result := validMatchResult()
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	consumer := &fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicMatchResults,
		Key:   messaging.MatchResultMessageKey(result.Symbol, result.DealID),
		Value: payload,
	}}
	applier := &fakeApplier{}
	worker := NewWorker(consumer, processor, applier)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if consumer.topic != messaging.TopicMatchResults {
		t.Fatalf("topic = %s, want %s", consumer.topic, messaging.TopicMatchResults)
	}
	if len(applier.plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(applier.plans))
	}
	if applier.plans[0].DealID != result.DealID || applier.plans[0].QuoteAmount != "200" {
		t.Fatalf("plan = %+v", applier.plans[0])
	}
}

func TestWorkerPropagatesConsumerError(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	consumerErr := errors.New("consumer failed")
	worker := NewWorker(&fakeConsumer{err: consumerErr}, processor, &fakeApplier{})

	err = worker.Run(context.Background())
	if !errors.Is(err, consumerErr) {
		t.Fatalf("Run() error = %v, want consumer error", err)
	}
}

func TestWorkerPropagatesApplierError(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	applierErr := errors.New("db unavailable")
	worker := NewWorker(&fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicMatchResults,
		Key:   "k",
		Value: validMatchResult(),
	}}, processor, &fakeApplier{err: applierErr})

	err = worker.Run(context.Background())
	if !errors.Is(err, applierErr) {
		t.Fatalf("Run() error = %v, want applier error", err)
	}
}

func TestWorkerIgnoresOtherSymbolMatchResult(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	result := validMatchResult()
	result.Symbol = "ETH-USDT"
	applier := &fakeApplier{}
	worker := NewWorker(&fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicMatchResults,
		Key:   messaging.MatchResultMessageKey(result.Symbol, result.DealID),
		Value: result,
	}}, processor, applier)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(applier.plans) != 0 {
		t.Fatalf("plans = %+v, want none", applier.plans)
	}
}

func TestWorkerRejectsInvalidPayload(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	worker := NewWorker(&fakeConsumer{message: messaging.Message{
		Topic: messaging.TopicMatchResults,
		Key:   "bad",
		Value: []byte(`not-json`),
	}}, processor, &fakeApplier{})

	err = worker.Run(context.Background())
	if !errors.Is(err, ErrInvalidMatchResult) {
		t.Fatalf("Run() error = %v, want ErrInvalidMatchResult", err)
	}
}
