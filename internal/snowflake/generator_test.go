package snowflake

import (
	"errors"
	"testing"
	"time"
)

func TestNewGeneratorRejectsInvalidNodeID(t *testing.T) {
	for _, nodeID := range []int64{-1, 1024} {
		_, err := NewGenerator(nodeID)
		if !errors.Is(err, ErrInvalidNodeID) {
			t.Fatalf("NewGenerator(%d) error = %v, want ErrInvalidNodeID", nodeID, err)
		}
	}
}

func TestNextIDReturnsPositiveIncreasingIDs(t *testing.T) {
	now := time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)
	calls := 0
	generator, err := NewGenerator(7,
		WithEpoch(now.Add(-time.Hour)),
		WithClock(func() time.Time {
			calls++
			return now.Add(time.Duration(calls) * time.Millisecond)
		}),
	)
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}

	first, err := generator.NextID()
	if err != nil {
		t.Fatalf("NextID() error = %v", err)
	}
	second, err := generator.NextID()
	if err != nil {
		t.Fatalf("NextID() error = %v", err)
	}

	if first <= 0 || second <= 0 {
		t.Fatalf("ids = %d, %d, want positive", first, second)
	}
	if second <= first {
		t.Fatalf("ids = %d, %d, want increasing", first, second)
	}
}

func TestNextIDIncrementsSequenceWithinSameMillisecond(t *testing.T) {
	now := time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)
	generator, err := NewGenerator(1, WithEpoch(now.Add(-time.Second)), WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}

	first, err := generator.NextID()
	if err != nil {
		t.Fatalf("NextID() error = %v", err)
	}
	second, err := generator.NextID()
	if err != nil {
		t.Fatalf("NextID() error = %v", err)
	}

	if second-first != 1 {
		t.Fatalf("id diff = %d, want 1 sequence increment", second-first)
	}
}

func TestNextIDEncodesNodeID(t *testing.T) {
	now := time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)
	generator, err := NewGenerator(513, WithEpoch(now.Add(-time.Second)), WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}

	id, err := generator.NextID()
	if err != nil {
		t.Fatalf("NextID() error = %v", err)
	}

	nodeID := (id >> sequenceBits) & maxNodeID
	if nodeID != 513 {
		t.Fatalf("encoded node id = %d, want 513", nodeID)
	}
}

func TestNextIDRejectsClockBackwards(t *testing.T) {
	first := time.Date(2026, 7, 16, 0, 0, 0, int(10*time.Millisecond), time.UTC)
	second := first.Add(-time.Millisecond)
	calls := 0

	generator, err := NewGenerator(1, WithEpoch(first.Add(-time.Second)), WithClock(func() time.Time {
		calls++
		if calls == 1 {
			return first
		}
		return second
	}))
	if err != nil {
		t.Fatalf("NewGenerator() error = %v", err)
	}

	if _, err := generator.NextID(); err != nil {
		t.Fatalf("first NextID() error = %v", err)
	}
	_, err = generator.NextID()
	if !errors.Is(err, ErrClockBackwards) {
		t.Fatalf("second NextID() error = %v, want ErrClockBackwards", err)
	}
}
