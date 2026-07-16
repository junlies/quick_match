package messaging

import (
	"errors"
	"fmt"
	"time"
)

var ErrUnsafeReliabilityConfig = errors.New("unsafe reliability config")

type ProducerAckPolicy string

const (
	ProducerAckAll    ProducerAckPolicy = "ALL"
	ProducerAckLeader ProducerAckPolicy = "LEADER"
)

type OffsetCommitPolicy string

const (
	OffsetCommitAfterHandlerSuccess OffsetCommitPolicy = "AFTER_HANDLER_SUCCESS"
	OffsetCommitAuto                OffsetCommitPolicy = "AUTO"
)

type IdempotencyPolicy string

const (
	IdempotencyRequired IdempotencyPolicy = "REQUIRED"
	IdempotencyDisabled IdempotencyPolicy = "DISABLED"
)

type ReliabilityConfig struct {
	ProducerAck          ProducerAckPolicy
	ProducerIdempotence  bool
	MaxRetries           int
	RetryBackoff         time.Duration
	OffsetCommit         OffsetCommitPolicy
	Idempotency          IdempotencyPolicy
	DeadLetterEnabled    bool
	CommitOffsetOnDLQ    bool
	MaxHandlerRetryCount int
}

func DefaultReliabilityConfig() ReliabilityConfig {
	return ReliabilityConfig{
		ProducerAck:          ProducerAckAll,
		ProducerIdempotence:  true,
		MaxRetries:           5,
		RetryBackoff:         100 * time.Millisecond,
		OffsetCommit:         OffsetCommitAfterHandlerSuccess,
		Idempotency:          IdempotencyRequired,
		DeadLetterEnabled:    true,
		CommitOffsetOnDLQ:    false,
		MaxHandlerRetryCount: 3,
	}
}

func (c ReliabilityConfig) Validate() error {
	if c.ProducerAck != ProducerAckAll {
		return fmt.Errorf("%w: producer ack must be ALL", ErrUnsafeReliabilityConfig)
	}
	if !c.ProducerIdempotence {
		return fmt.Errorf("%w: producer idempotence must be enabled", ErrUnsafeReliabilityConfig)
	}
	if c.MaxRetries < 0 {
		return fmt.Errorf("%w: max retries must be non-negative", ErrUnsafeReliabilityConfig)
	}
	if c.RetryBackoff <= 0 {
		return fmt.Errorf("%w: retry backoff must be positive", ErrUnsafeReliabilityConfig)
	}
	if c.OffsetCommit != OffsetCommitAfterHandlerSuccess {
		return fmt.Errorf("%w: offset commit must happen after handler success", ErrUnsafeReliabilityConfig)
	}
	if c.Idempotency != IdempotencyRequired {
		return fmt.Errorf("%w: idempotency must be required", ErrUnsafeReliabilityConfig)
	}
	if c.MaxHandlerRetryCount < 0 {
		return fmt.Errorf("%w: handler retry count must be non-negative", ErrUnsafeReliabilityConfig)
	}

	return nil
}
