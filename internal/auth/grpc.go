package auth

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var ErrPermissionDenied = errors.New("permission denied")

type Principal struct {
	Subject string
	Roles   []string
}

type TokenVerifier interface {
	Verify(context.Context, string) (Principal, error)
}

type Authorizer interface {
	Allow(Principal, string) bool
}

func UnaryServerInterceptor(verifier TokenVerifier, authorizer Authorizer) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if verifier == nil {
			return nil, status.Error(codes.Unauthenticated, "auth verifier is not configured")
		}
		token := bearerToken(ctx)
		if token == "" {
			return nil, status.Error(codes.Unauthenticated, "missing bearer token")
		}
		principal, err := verifier.Verify(ctx, token)
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, err.Error())
		}
		if authorizer != nil && !authorizer.Allow(principal, info.FullMethod) {
			return nil, status.Error(codes.PermissionDenied, ErrPermissionDenied.Error())
		}
		return handler(ctx, req)
	}
}

func bearerToken(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	values := md.Get("authorization")
	if len(values) == 0 {
		return ""
	}
	const prefix = "bearer "
	value := values[0]
	if !strings.HasPrefix(strings.ToLower(value), prefix) {
		return ""
	}
	return strings.TrimSpace(value[len(prefix):])
}
