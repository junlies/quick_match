package snowflakegrpc_test

import (
	"context"
	"errors"
	"net"
	"testing"

	snowflakev1 "github.com/summer/quick_match/api/snowflake/v1"
	"github.com/summer/quick_match/internal/snowflakegrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type fakeGenerator struct {
	id  int64
	err error
}

func (g fakeGenerator) NextID() (int64, error) {
	if g.err != nil {
		return 0, g.err
	}
	return g.id, nil
}

func TestNextID(t *testing.T) {
	client, cleanup := newTestClient(t, fakeGenerator{id: 9001})
	defer cleanup()

	resp, err := client.NextID(context.Background(), &snowflakev1.NextIDRequest{})
	if err != nil {
		t.Fatalf("NextID() error = %v", err)
	}
	if resp.Id != 9001 {
		t.Fatalf("id = %d, want 9001", resp.Id)
	}
}

func TestNextIDMapsGeneratorError(t *testing.T) {
	client, cleanup := newTestClient(t, fakeGenerator{err: errors.New("clock moved backwards")})
	defer cleanup()

	_, err := client.NextID(context.Background(), &snowflakev1.NextIDRequest{})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("NextID() error = %v, want Unavailable", err)
	}
}

func TestNextIDRejectsInvalidGeneratedID(t *testing.T) {
	client, cleanup := newTestClient(t, fakeGenerator{id: 0})
	defer cleanup()

	_, err := client.NextID(context.Background(), &snowflakev1.NextIDRequest{})
	if status.Code(err) != codes.Internal {
		t.Fatalf("NextID() error = %v, want Internal", err)
	}
}

func newTestClient(t *testing.T, generator fakeGenerator) (snowflakev1.SnowflakeServiceClient, func()) {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	snowflakev1.RegisterSnowflakeServiceServer(server, snowflakegrpc.NewServer(generator))

	go func() {
		if err := server.Serve(listener); err != nil {
			t.Errorf("Serve() error = %v", err)
		}
	}()

	conn, err := grpc.DialContext(
		context.Background(),
		"bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("DialContext() error = %v", err)
	}

	cleanup := func() {
		_ = conn.Close()
		server.Stop()
		_ = listener.Close()
	}
	return snowflakev1.NewSnowflakeServiceClient(conn), cleanup
}
