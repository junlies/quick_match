package auth

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type fakeVerifier struct{ err error }

func (v fakeVerifier) Verify(context.Context, string) (Principal, error) {
	if v.err != nil {
		return Principal{}, v.err
	}
	return Principal{Subject: "user:42", Roles: []string{"user"}}, nil
}

type fakeAuthorizer bool

func (a fakeAuthorizer) Allow(Principal, string) bool { return bool(a) }

func TestUnaryServerInterceptorRejectsMissingToken(t *testing.T) {
	_, err := UnaryServerInterceptor(fakeVerifier{}, nil)(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/method"}, passthrough)
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("code = %s, want Unauthenticated", status.Code(err))
	}
}

func TestUnaryServerInterceptorRejectsPermissionDenied(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer token"))
	_, err := UnaryServerInterceptor(fakeVerifier{}, fakeAuthorizer(false))(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/svc/method"}, passthrough)
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %s, want PermissionDenied", status.Code(err))
	}
}

func TestUnaryServerInterceptorAllowsRequest(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer token"))
	resp, err := UnaryServerInterceptor(fakeVerifier{}, fakeAuthorizer(true))(ctx, "req", &grpc.UnaryServerInfo{FullMethod: "/svc/method"}, passthrough)
	if err != nil {
		t.Fatalf("interceptor error = %v", err)
	}
	if resp != "ok" {
		t.Fatalf("resp = %v, want ok", resp)
	}
}

func TestUnaryServerInterceptorRejectsInvalidToken(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer token"))
	_, err := UnaryServerInterceptor(fakeVerifier{err: errors.New("bad token")}, nil)(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/svc/method"}, passthrough)
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("code = %s, want Unauthenticated", status.Code(err))
	}
}

func passthrough(context.Context, any) (any, error) {
	return "ok", nil
}
