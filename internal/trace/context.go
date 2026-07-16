package trace

import "context"

type contextKey struct{}

func WithTraceID(ctx context.Context, traceID string) context.Context {
	if traceID == "" {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, traceID)
}

func TraceID(ctx context.Context) string {
	value, _ := ctx.Value(contextKey{}).(string)
	return value
}
