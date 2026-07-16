package messaging

import (
	"errors"
	"testing"
	"time"
)

func TestDefaultReliabilityConfig(t *testing.T) {
	config := DefaultReliabilityConfig()

	if config.ProducerAck != ProducerAckAll {
		t.Fatalf("ProducerAck = %s, want %s", config.ProducerAck, ProducerAckAll)
	}
	if !config.ProducerIdempotence {
		t.Fatal("ProducerIdempotence = false, want true")
	}
	if config.MaxRetries != 5 {
		t.Fatalf("MaxRetries = %d, want 5", config.MaxRetries)
	}
	if config.RetryBackoff != 100*time.Millisecond {
		t.Fatalf("RetryBackoff = %s, want 100ms", config.RetryBackoff)
	}
	if config.OffsetCommit != OffsetCommitAfterHandlerSuccess {
		t.Fatalf("OffsetCommit = %s, want %s", config.OffsetCommit, OffsetCommitAfterHandlerSuccess)
	}
	if config.Idempotency != IdempotencyRequired {
		t.Fatalf("Idempotency = %s, want %s", config.Idempotency, IdempotencyRequired)
	}
	if !config.DeadLetterEnabled {
		t.Fatal("DeadLetterEnabled = false, want true")
	}
	if err := config.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestReliabilityConfigRejectsUnsafeValues(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(ReliabilityConfig) ReliabilityConfig
	}{
		{name: "missing producer ack", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.ProducerAck = ""; return c }},
		{name: "leader only ack", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.ProducerAck = ProducerAckLeader; return c }},
		{name: "producer idempotence disabled", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.ProducerIdempotence = false; return c }},
		{name: "negative retries", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.MaxRetries = -1; return c }},
		{name: "zero backoff", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.RetryBackoff = 0; return c }},
		{name: "auto offset commit", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.OffsetCommit = OffsetCommitAuto; return c }},
		{name: "idempotency disabled", mutate: func(c ReliabilityConfig) ReliabilityConfig { c.Idempotency = IdempotencyDisabled; return c }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.mutate(DefaultReliabilityConfig()).Validate()
			if !errors.Is(err, ErrUnsafeReliabilityConfig) {
				t.Fatalf("Validate() error = %v, want ErrUnsafeReliabilityConfig", err)
			}
		})
	}
}
