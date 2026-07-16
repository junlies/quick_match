package runtimekit

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestSignalContextCancelFuncCancelsContext(t *testing.T) {
	ctx, cancel := SignalContext(context.Background(), os.Interrupt)
	cancel()

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("context was not canceled")
	}
}

func TestSignalContextCancelsOnSignal(t *testing.T) {
	ctx, cancel := SignalContext(context.Background(), os.Interrupt)
	defer cancel()

	process, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatalf("FindProcess() error = %v", err)
	}
	if err := process.Signal(os.Interrupt); err != nil {
		t.Fatalf("Signal() error = %v", err)
	}

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("context was not canceled by signal")
	}
}

func TestLogFieldConstants(t *testing.T) {
	fields := map[string]string{
		"service":   FieldService,
		"symbol":    FieldSymbol,
		"order_id":  FieldOrderID,
		"deal_id":   FieldDealID,
		"user_id":   FieldUserID,
		"topic":     FieldTopic,
		"partition": FieldPartition,
		"offset":    FieldOffset,
		"error":     FieldError,
	}

	for want, got := range fields {
		if got != want {
			t.Fatalf("field constant = %q, want %q", got, want)
		}
	}
}
