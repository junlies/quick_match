package trace

import (
	"context"
	"testing"
)

func TestTraceIDContext(t *testing.T) {
	ctx := WithTraceID(context.Background(), "trace-1")
	if TraceID(ctx) != "trace-1" {
		t.Fatalf("TraceID() = %q", TraceID(ctx))
	}
}
