package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/metrics"
)

var (
	ErrProducer    = errors.New("producer error")
	ErrRateLimited = errors.New("rate limited")
)

type Limiter interface {
	Allow() bool
}

type FreezeRequest struct {
	UserID         int64
	OrderID        int64
	Symbol         string
	Asset          string
	Amount         string
	IdempotencyKey string
}

type Freezer interface {
	Freeze(context.Context, FreezeRequest) error
}

type IdempotencyStore interface {
	LookupSubmit(context.Context, int64, string) (NormalizedOrder, bool, error)
	SaveSubmit(context.Context, int64, string, NormalizedOrder) error
}

type FreezeCompensator interface {
	ReleaseFreeze(context.Context, FreezeRequest) error
}

type SubmitterOption func(*Submitter)

type Submitter struct {
	validator   *Validator
	producer    messaging.Producer
	limiter     Limiter
	freezer     Freezer
	risk        RiskChecker
	auditor     RiskAuditor
	metrics     metrics.Recorder
	idempotency IdempotencyStore
	clock       func() time.Time
}

func NewSubmitter(validator *Validator, producer messaging.Producer, opts ...SubmitterOption) *Submitter {
	submitter := &Submitter{
		validator: validator,
		producer:  producer,
		metrics:   metrics.NopRecorder{},
		clock:     time.Now,
	}
	for _, opt := range opts {
		opt(submitter)
	}
	return submitter
}

func WithClock(clock func() time.Time) SubmitterOption {
	return func(submitter *Submitter) {
		if clock != nil {
			submitter.clock = clock
		}
	}
}

func WithLimiter(limiter Limiter) SubmitterOption {
	return func(submitter *Submitter) {
		submitter.limiter = limiter
	}
}

func WithFreezer(freezer Freezer) SubmitterOption {
	return func(submitter *Submitter) {
		submitter.freezer = freezer
	}
}

func WithRiskChecker(risk RiskChecker) SubmitterOption {
	return func(submitter *Submitter) {
		submitter.risk = risk
	}
}

func WithRiskAuditor(auditor RiskAuditor) SubmitterOption {
	return func(submitter *Submitter) {
		submitter.auditor = auditor
	}
}

func WithMetrics(recorder metrics.Recorder) SubmitterOption {
	return func(submitter *Submitter) {
		if recorder != nil {
			submitter.metrics = recorder
		}
	}
}

func WithIdempotencyStore(store IdempotencyStore) SubmitterOption {
	return func(submitter *Submitter) {
		submitter.idempotency = store
	}
}

func (s *Submitter) SubmitLimitOrder(ctx context.Context, req SubmitRequest) (NormalizedOrder, error) {
	start := s.clock()
	s.metrics.Inc("order.requests", metrics.Labels{"symbol": req.Symbol})
	defer func() {
		s.metrics.Observe("order.e2e_latency_ms", float64(s.clock().Sub(start).Milliseconds()), metrics.Labels{"symbol": req.Symbol})
	}()
	if s.validator == nil {
		s.metrics.Inc("order.rejects", metrics.Labels{"reason": "invalid_submitter"})
		return NormalizedOrder{}, fmt.Errorf("%w: validator is nil", ErrInvalidOrder)
	}
	if s.producer == nil {
		s.metrics.Inc("order.rejects", metrics.Labels{"reason": "producer_missing"})
		return NormalizedOrder{}, fmt.Errorf("%w: producer is nil", ErrProducer)
	}
	if s.limiter != nil && !s.limiter.Allow() {
		s.metrics.Inc("order.rejects", metrics.Labels{"reason": "rate_limited"})
		return NormalizedOrder{}, ErrRateLimited
	}
	if s.idempotency != nil && req.ClientRequestID != "" {
		if existing, ok, err := s.idempotency.LookupSubmit(ctx, req.UserID, req.ClientRequestID); err != nil {
			return NormalizedOrder{}, err
		} else if ok {
			return existing, nil
		}
	}

	normalized, err := s.validator.NormalizeLimitOrder(ctx, req)
	if err != nil {
		s.metrics.Inc("order.rejects", metrics.Labels{"reason": "validation"})
		return NormalizedOrder{}, err
	}
	if s.risk != nil {
		decision, err := s.risk.CheckOrder(ctx, normalized)
		if err != nil {
			return NormalizedOrder{}, err
		}
		if !decision.Allow {
			if err := s.auditRiskReject(ctx, normalized, decision.Reason); err != nil {
				return NormalizedOrder{}, err
			}
			return NormalizedOrder{}, RiskRejectedError{Reason: decision.Reason}
		}
	}
	var freezeReq FreezeRequest
	if s.freezer != nil {
		freezeReq = FreezeRequest{
			UserID:         normalized.UserID,
			OrderID:        normalized.ID,
			Symbol:         normalized.Symbol,
			Asset:          normalized.FreezeAsset,
			Amount:         normalized.FreezeAmount,
			IdempotencyKey: fmt.Sprintf("order:%d:freeze", normalized.ID),
		}
		if err := s.freezer.Freeze(ctx, freezeReq); err != nil {
			s.metrics.Inc("order.freeze_failures", metrics.Labels{"symbol": normalized.Symbol})
			return NormalizedOrder{}, err
		}
	}

	event := messaging.OrderSubmitted{
		SchemaVersion:       messaging.CurrentSchemaVersion,
		EventID:             fmt.Sprintf("order:%d", normalized.ID),
		EventType:           messaging.EventOrderSubmitted,
		OrderID:             normalized.ID,
		UserID:              normalized.UserID,
		AccountGroupID:      normalized.AccountGroupID,
		ClientRequestID:     normalized.ClientRequestID,
		Symbol:              normalized.Symbol,
		Side:                string(normalized.Side),
		TimeInForce:         string(normalized.TimeInForce),
		PostOnly:            normalized.PostOnly,
		SelfTradePrevention: string(normalized.SelfTradePrevention),
		Price:               normalized.Price,
		Quantity:            normalized.Quantity,
		ExpiresAtMillis:     normalized.ExpiresAtMillis,
		CreatedAtMillis:     s.clock().UnixMilli(),
	}
	publishStart := s.clock()
	if err := s.producer.Publish(ctx, messaging.TopicOrders, messaging.OrderMessageKey(normalized.Symbol), event); err != nil {
		if compensator, ok := s.freezer.(FreezeCompensator); ok {
			if releaseErr := compensator.ReleaseFreeze(ctx, freezeReq); releaseErr != nil {
				return NormalizedOrder{}, fmt.Errorf("%w: publish failed: %v; release freeze failed: %w", ErrProducer, err, releaseErr)
			}
		}
		s.metrics.Inc("order.rejects", metrics.Labels{"reason": "producer"})
		return NormalizedOrder{}, fmt.Errorf("%w: %w", ErrProducer, err)
	}
	s.metrics.Observe("order.kafka_publish_latency_ms", float64(s.clock().Sub(publishStart).Milliseconds()), metrics.Labels{"symbol": normalized.Symbol})
	if s.idempotency != nil && normalized.ClientRequestID != "" {
		if err := s.idempotency.SaveSubmit(ctx, normalized.UserID, normalized.ClientRequestID, normalized); err != nil {
			return NormalizedOrder{}, err
		}
	}

	return normalized, nil
}

func (s *Submitter) auditRiskReject(ctx context.Context, normalized NormalizedOrder, reason string) error {
	if s.auditor == nil {
		return nil
	}
	if reason == "" {
		reason = "UNSPECIFIED"
	}
	return s.auditor.RecordRiskDecision(ctx, RiskAuditEvent{
		OrderID:         normalized.ID,
		UserID:          normalized.UserID,
		AccountGroupID:  normalized.AccountGroupID,
		Symbol:          normalized.Symbol,
		Reason:          reason,
		CreatedAtMillis: s.clock().UnixMilli(),
	})
}

func (s *Submitter) CancelOrder(ctx context.Context, req CancelRequest) (NormalizedCancel, error) {
	if err := s.preflight(); err != nil {
		return NormalizedCancel{}, err
	}

	normalized, err := s.validator.NormalizeCancel(ctx, req)
	if err != nil {
		return NormalizedCancel{}, err
	}

	event := messaging.OrderCancelRequested{
		SchemaVersion:   messaging.CurrentSchemaVersion,
		EventID:         fmt.Sprintf("cancel:%d", normalized.OrderID),
		EventType:       messaging.EventOrderCancelRequested,
		OrderID:         normalized.OrderID,
		UserID:          normalized.UserID,
		AccountGroupID:  normalized.AccountGroupID,
		ClientRequestID: normalized.ClientRequestID,
		Symbol:          normalized.Symbol,
		CreatedAtMillis: s.clock().UnixMilli(),
	}
	if err := s.producer.Publish(ctx, messaging.TopicOrders, messaging.OrderMessageKey(normalized.Symbol), event); err != nil {
		return NormalizedCancel{}, fmt.Errorf("%w: %w", ErrProducer, err)
	}

	return normalized, nil
}

func (s *Submitter) AmendLimitOrder(ctx context.Context, req AmendRequest) (NormalizedAmend, error) {
	if err := s.preflight(); err != nil {
		return NormalizedAmend{}, err
	}

	normalized, err := s.validator.NormalizeAmend(ctx, req)
	if err != nil {
		return NormalizedAmend{}, err
	}

	event := messaging.OrderAmendRequested{
		SchemaVersion:   messaging.CurrentSchemaVersion,
		EventID:         fmt.Sprintf("amend:%d", normalized.OrderID),
		EventType:       messaging.EventOrderAmendRequested,
		OrderID:         normalized.OrderID,
		UserID:          normalized.UserID,
		AccountGroupID:  normalized.AccountGroupID,
		ClientRequestID: normalized.ClientRequestID,
		Symbol:          normalized.Symbol,
		Price:           normalized.Price,
		Quantity:        normalized.Quantity,
		CreatedAtMillis: s.clock().UnixMilli(),
	}
	if err := s.producer.Publish(ctx, messaging.TopicOrders, messaging.OrderMessageKey(normalized.Symbol), event); err != nil {
		return NormalizedAmend{}, fmt.Errorf("%w: %w", ErrProducer, err)
	}

	return normalized, nil
}

func (s *Submitter) preflight() error {
	if s.validator == nil {
		return fmt.Errorf("%w: validator is nil", ErrInvalidOrder)
	}
	if s.producer == nil {
		return fmt.Errorf("%w: producer is nil", ErrProducer)
	}
	if s.limiter != nil && !s.limiter.Allow() {
		return ErrRateLimited
	}

	return nil
}
