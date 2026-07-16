package order

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/metrics"
)

type fakeProducer struct {
	err      error
	messages []publishedMessage
}

type fakeLimiter struct {
	allowed bool
	calls   int
}

type fakeFreezer struct {
	err             error
	releaseErr      error
	requests        []FreezeRequest
	releaseRequests []FreezeRequest
}

type fakeRiskChecker struct {
	err      error
	decision RiskDecision
	requests []NormalizedOrder
}

type fakeRiskAuditor struct {
	err    error
	events []RiskAuditEvent
}

type fakeIdempotencyStore struct {
	existing NormalizedOrder
	ok       bool
	saved    []NormalizedOrder
}

type publishedMessage struct {
	topic string
	key   string
	value any
}

func (p *fakeProducer) Publish(_ context.Context, topic string, key string, value any) error {
	if p.err != nil {
		return p.err
	}
	p.messages = append(p.messages, publishedMessage{topic: topic, key: key, value: value})
	return nil
}

func (l *fakeLimiter) Allow() bool {
	l.calls++
	return l.allowed
}

func (f *fakeFreezer) Freeze(_ context.Context, req FreezeRequest) error {
	if f.err != nil {
		return f.err
	}
	f.requests = append(f.requests, req)
	return nil
}

func (f *fakeFreezer) ReleaseFreeze(_ context.Context, req FreezeRequest) error {
	if f.releaseErr != nil {
		return f.releaseErr
	}
	f.releaseRequests = append(f.releaseRequests, req)
	return nil
}

func (r *fakeRiskChecker) CheckOrder(_ context.Context, normalized NormalizedOrder) (RiskDecision, error) {
	if r.err != nil {
		return RiskDecision{}, r.err
	}
	r.requests = append(r.requests, normalized)
	if !r.decision.Allow && r.decision.Reason == "" {
		return RiskDecision{Allow: true}, nil
	}
	return r.decision, nil
}

func (a *fakeRiskAuditor) RecordRiskDecision(_ context.Context, event RiskAuditEvent) error {
	if a.err != nil {
		return a.err
	}
	a.events = append(a.events, event)
	return nil
}

func (s *fakeIdempotencyStore) LookupSubmit(context.Context, int64, string) (NormalizedOrder, bool, error) {
	return s.existing, s.ok, nil
}

func (s *fakeIdempotencyStore) SaveSubmit(_ context.Context, _ int64, _ string, normalized NormalizedOrder) error {
	s.saved = append(s.saved, normalized)
	return nil
}

func TestSubmitterPublishesNormalizedOrder(t *testing.T) {
	producer := &fakeProducer{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithClock(func() time.Time {
			return time.UnixMilli(123456789)
		}),
	)

	normalized, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if normalized.ID != 1001 || normalized.Price != 6312345 || normalized.Quantity != 123450 {
		t.Fatalf("normalized = %+v", normalized)
	}

	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	message := producer.messages[0]
	if message.topic != messaging.TopicOrders || message.key != messaging.OrderMessageKey("BTC-USDT") {
		t.Fatalf("published topic/key = %s/%s", message.topic, message.key)
	}

	event, ok := message.value.(messaging.OrderSubmitted)
	if !ok {
		t.Fatalf("published value = %T, want messaging.OrderSubmitted", message.value)
	}
	if event.EventID != "order:1001" ||
		event.EventType != messaging.EventOrderSubmitted ||
		event.OrderID != 1001 ||
		event.UserID != 42 ||
		event.AccountGroupID != 0 ||
		event.Symbol != "BTC-USDT" ||
		event.Side != string(SideBuy) ||
		event.TimeInForce != string(TimeInForceGTC) ||
		event.PostOnly ||
		event.SelfTradePrevention != string(SelfTradePreventionCancelTaker) ||
		event.Price != 6312345 ||
		event.Quantity != 123450 ||
		event.CreatedAtMillis != 123456789 {
		t.Fatalf("published event = %+v", event)
	}
}

func TestSubmitterRecordsMetrics(t *testing.T) {
	recorder := metrics.NewMemoryRecorder()
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		&fakeProducer{},
		WithMetrics(recorder),
		WithClock(func() time.Time {
			return time.UnixMilli(1000)
		}),
	)

	if _, err := submitter.SubmitLimitOrder(context.Background(), validRequest()); err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if len(recorder.Counters) == 0 {
		t.Fatalf("counters = %+v, want order request counter", recorder.Counters)
	}
	if len(recorder.Observations) == 0 {
		t.Fatalf("observations = %+v, want latency observations", recorder.Observations)
	}
}

func TestSubmitterReturnsIdempotentSubmitWithoutPublishing(t *testing.T) {
	producer := &fakeProducer{}
	existing := NormalizedOrder{ID: 1001, UserID: 42, ClientRequestID: "req-1", Symbol: "BTC-USDT"}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithIdempotencyStore(&fakeIdempotencyStore{existing: existing, ok: true}),
	)
	req := validRequest()
	req.ClientRequestID = "req-1"

	got, err := submitter.SubmitLimitOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if got.ID != existing.ID || len(producer.messages) != 0 {
		t.Fatalf("got=%+v published=%d", got, len(producer.messages))
	}
}

func TestSubmitterSavesIdempotentSubmitAfterPublishing(t *testing.T) {
	store := &fakeIdempotencyStore{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		&fakeProducer{},
		WithIdempotencyStore(store),
	)
	req := validRequest()
	req.ClientRequestID = "req-1"

	if _, err := submitter.SubmitLimitOrder(context.Background(), req); err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if len(store.saved) != 1 || store.saved[0].ClientRequestID != "req-1" {
		t.Fatalf("saved = %+v", store.saved)
	}
}

func TestSubmitterFreezesFundsBeforePublishing(t *testing.T) {
	producer := &fakeProducer{}
	freezer := &fakeFreezer{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithFreezer(freezer),
	)

	if _, err := submitter.SubmitLimitOrder(context.Background(), validRequest()); err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if len(freezer.requests) != 1 {
		t.Fatalf("freeze requests = %d, want 1", len(freezer.requests))
	}
	req := freezer.requests[0]
	if req.UserID != 42 ||
		req.OrderID != 1001 ||
		req.Symbol != "BTC-USDT" ||
		req.Asset != "USDT" ||
		req.Amount != "779258990250" ||
		req.IdempotencyKey != "order:1001:freeze" {
		t.Fatalf("freeze request = %+v", req)
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
}

func TestSubmitterChecksRiskBeforeFreezeAndPublish(t *testing.T) {
	producer := &fakeProducer{}
	freezer := &fakeFreezer{}
	risk := &fakeRiskChecker{decision: RiskDecision{Allow: true}}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithRiskChecker(risk),
		WithFreezer(freezer),
	)

	if _, err := submitter.SubmitLimitOrder(context.Background(), validRequest()); err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if len(risk.requests) != 1 {
		t.Fatalf("risk requests = %d, want 1", len(risk.requests))
	}
	if risk.requests[0].NotionalAmount != "779258990250" {
		t.Fatalf("risk notional = %q, want 779258990250", risk.requests[0].NotionalAmount)
	}
	if len(freezer.requests) != 1 || len(producer.messages) != 1 {
		t.Fatalf("freeze/publish = %d/%d, want 1/1", len(freezer.requests), len(producer.messages))
	}
}

func TestSubmitterRejectsRiskBeforeFreezeAndPublish(t *testing.T) {
	producer := &fakeProducer{}
	freezer := &fakeFreezer{}
	auditor := &fakeRiskAuditor{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithRiskChecker(&fakeRiskChecker{decision: RiskDecision{Allow: false, Reason: RiskReasonAccountFrozen}}),
		WithRiskAuditor(auditor),
		WithFreezer(freezer),
		WithClock(func() time.Time { return time.UnixMilli(2222) }),
	)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, ErrRiskRejected) {
		t.Fatalf("SubmitLimitOrder() error = %v, want ErrRiskRejected", err)
	}
	if len(freezer.requests) != 0 {
		t.Fatalf("freeze requests = %d, want 0", len(freezer.requests))
	}
	if len(producer.messages) != 0 {
		t.Fatalf("published messages = %d, want 0", len(producer.messages))
	}
	if len(auditor.events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(auditor.events))
	}
	event := auditor.events[0]
	if event.OrderID != 1001 || event.UserID != 42 || event.Symbol != "BTC-USDT" || event.Reason != RiskReasonAccountFrozen || event.CreatedAtMillis != 2222 {
		t.Fatalf("audit event = %+v", event)
	}
}

func TestSubmitterDoesNotFreezeWhenRiskAuditFails(t *testing.T) {
	auditErr := errors.New("audit unavailable")
	producer := &fakeProducer{}
	freezer := &fakeFreezer{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithRiskChecker(&fakeRiskChecker{decision: RiskDecision{Allow: false, Reason: RiskReasonSymbolNotAllowed}}),
		WithRiskAuditor(&fakeRiskAuditor{err: auditErr}),
		WithFreezer(freezer),
	)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, auditErr) {
		t.Fatalf("SubmitLimitOrder() error = %v, want audit error", err)
	}
	if len(freezer.requests) != 0 || len(producer.messages) != 0 {
		t.Fatalf("freeze/publish = %d/%d, want 0/0", len(freezer.requests), len(producer.messages))
	}
}

func TestSubmitterDoesNotPublishWhenFreezeFails(t *testing.T) {
	producer := &fakeProducer{}
	freezeErr := errors.New("insufficient balance")
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithFreezer(&fakeFreezer{err: freezeErr}),
	)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, freezeErr) {
		t.Fatalf("SubmitLimitOrder() error = %v, want freeze error", err)
	}
	if len(producer.messages) != 0 {
		t.Fatalf("published messages = %d, want 0", len(producer.messages))
	}
}

func TestSubmitterReleasesFreezeWhenPublishFails(t *testing.T) {
	producerErr := errors.New("kafka unavailable")
	producer := &fakeProducer{err: producerErr}
	freezer := &fakeFreezer{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithFreezer(freezer),
	)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, ErrProducer) || !errors.Is(err, producerErr) {
		t.Fatalf("SubmitLimitOrder() error = %v, want producer error", err)
	}
	if len(freezer.requests) != 1 {
		t.Fatalf("freeze requests = %d, want 1", len(freezer.requests))
	}
	if len(freezer.releaseRequests) != 1 {
		t.Fatalf("release requests = %d, want 1", len(freezer.releaseRequests))
	}
	if freezer.releaseRequests[0] != freezer.requests[0] {
		t.Fatalf("release request = %+v, want %+v", freezer.releaseRequests[0], freezer.requests[0])
	}
}

func TestSubmitterReturnsReleaseErrorWhenPublishCompensationFails(t *testing.T) {
	producerErr := errors.New("kafka unavailable")
	releaseErr := errors.New("release unavailable")
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		&fakeProducer{err: producerErr},
		WithFreezer(&fakeFreezer{releaseErr: releaseErr}),
	)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, ErrProducer) || !errors.Is(err, releaseErr) {
		t.Fatalf("SubmitLimitOrder() error = %v, want producer and release errors", err)
	}
}

func TestSubmitterPublishesCancelOrderRequest(t *testing.T) {
	producer := &fakeProducer{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithClock(func() time.Time {
			return time.UnixMilli(123456789)
		}),
	)

	result, err := submitter.CancelOrder(context.Background(), CancelRequest{UserID: 42, AccountGroupID: 9001, OrderID: 1001, Symbol: "BTC-USDT"})
	if err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	if result.OrderID != 1001 || result.Symbol != "BTC-USDT" {
		t.Fatalf("result = %+v", result)
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	if producer.messages[0].key != messaging.OrderMessageKey("BTC-USDT") {
		t.Fatalf("cancel key = %s, want symbol key", producer.messages[0].key)
	}
	event, ok := producer.messages[0].value.(messaging.OrderCancelRequested)
	if !ok {
		t.Fatalf("published value = %T, want OrderCancelRequested", producer.messages[0].value)
	}
	if event.EventType != messaging.EventOrderCancelRequested ||
		event.OrderID != 1001 ||
		event.UserID != 42 ||
		event.AccountGroupID != 9001 ||
		event.Symbol != "BTC-USDT" ||
		event.CreatedAtMillis != 123456789 {
		t.Fatalf("event = %+v", event)
	}
}

func TestSubmitterPublishesAmendOrderRequest(t *testing.T) {
	producer := &fakeProducer{}
	submitter := NewSubmitter(
		NewValidator(testProvider(testSymbol())),
		producer,
		WithClock(func() time.Time {
			return time.UnixMilli(123456789)
		}),
	)

	result, err := submitter.AmendLimitOrder(context.Background(), AmendRequest{
		UserID:         42,
		AccountGroupID: 9001,
		OrderID:        1001,
		Symbol:         "BTC-USDT",
		Price:          "63123.45",
		Quantity:       "0.00123450",
	})
	if err != nil {
		t.Fatalf("AmendLimitOrder() error = %v", err)
	}
	if result.Price != 6312345 || result.Quantity != 123450 {
		t.Fatalf("result = %+v", result)
	}
	event, ok := producer.messages[0].value.(messaging.OrderAmendRequested)
	if !ok {
		t.Fatalf("published value = %T, want OrderAmendRequested", producer.messages[0].value)
	}
	if event.EventType != messaging.EventOrderAmendRequested ||
		event.OrderID != 1001 ||
		event.Price != 6312345 ||
		event.Quantity != 123450 ||
		event.CreatedAtMillis != 123456789 {
		t.Fatalf("event = %+v", event)
	}
	if producer.messages[0].key != messaging.OrderMessageKey("BTC-USDT") {
		t.Fatalf("amend key = %s, want symbol key", producer.messages[0].key)
	}
}

func TestSubmitterReturnsProducerError(t *testing.T) {
	producerErr := errors.New("kafka unavailable")
	submitter := NewSubmitter(NewValidator(testProvider(testSymbol())), &fakeProducer{err: producerErr})

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, producerErr) {
		t.Fatalf("SubmitLimitOrder() error = %v, want producer error", err)
	}
	if !errors.Is(err, ErrProducer) {
		t.Fatalf("SubmitLimitOrder() error = %v, want ErrProducer wrapper", err)
	}
}

func TestSubmitterRejectsMissingProducer(t *testing.T) {
	submitter := NewSubmitter(NewValidator(testProvider(testSymbol())), nil)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, ErrProducer) {
		t.Fatalf("SubmitLimitOrder() error = %v, want ErrProducer", err)
	}
}

func TestSubmitterAppliesLimiterBeforeValidationAndPublish(t *testing.T) {
	provider := testProvider(testSymbol())
	producer := &fakeProducer{}
	limiter := &fakeLimiter{allowed: false}
	submitter := NewSubmitter(
		NewValidator(provider),
		producer,
		WithLimiter(limiter),
	)

	_, err := submitter.SubmitLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("SubmitLimitOrder() error = %v, want ErrRateLimited", err)
	}
	if limiter.calls != 1 {
		t.Fatalf("limiter calls = %d, want 1", limiter.calls)
	}
	if len(provider.calls) != 0 {
		t.Fatalf("provider calls = %v, want none", provider.calls)
	}
	if len(producer.messages) != 0 {
		t.Fatalf("published messages = %d, want 0", len(producer.messages))
	}
}
