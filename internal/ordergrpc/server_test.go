package ordergrpc_test

import (
	"context"
	"errors"
	"net"
	"testing"

	orderv1 "github.com/summer/quick_match/api/order/v1"
	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/internal/ordergrpc"
	symbolrules "github.com/summer/quick_match/internal/symbol"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type fakeSymbolProvider struct {
	symbol symbolrules.Symbol
	err    error
}

type fakeIDGenerator struct {
	id  int64
	err error
}

type recordingProducer struct {
	err      error
	messages int
}

type rejectingLimiter struct{}

func (g fakeIDGenerator) NextID() (int64, error) {
	if g.err != nil {
		return 0, g.err
	}
	return g.id, nil
}

func (p fakeSymbolProvider) GetSymbol(_ context.Context, code string) (symbolrules.Symbol, error) {
	if p.err != nil {
		return symbolrules.Symbol{}, p.err
	}
	if code != p.symbol.Code {
		return symbolrules.Symbol{}, order.ErrSymbolUnavailable
	}
	return p.symbol, nil
}

func (p *recordingProducer) Publish(_ context.Context, _ string, _ string, _ any) error {
	if p.err != nil {
		return p.err
	}
	p.messages++
	return nil
}

func (rejectingLimiter) Allow() bool {
	return false
}

func TestSubmitLimitOrder(t *testing.T) {
	producer := &recordingProducer{}
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{symbol: testSymbol()}),
		producer,
	))
	defer cleanup()

	resp, err := client.SubmitLimitOrder(context.Background(), &orderv1.SubmitLimitOrderRequest{
		UserId:              42,
		AccountGroupId:      9001,
		OrderId:             1001,
		Symbol:              "BTC-USDT",
		Side:                orderv1.Side_SIDE_BUY,
		TimeInForce:         orderv1.TimeInForce_TIME_IN_FORCE_IOC,
		PostOnly:            true,
		SelfTradePrevention: orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_MAKER,
		Price:               "63123.45",
		Quantity:            "0.00123450",
	})
	if err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}

	if resp.OrderId != 1001 ||
		resp.Symbol != "BTC-USDT" ||
		resp.AccountGroupId != 9001 ||
		resp.Side != orderv1.Side_SIDE_BUY ||
		resp.TimeInForce != orderv1.TimeInForce_TIME_IN_FORCE_IOC ||
		!resp.PostOnly ||
		resp.SelfTradePrevention != orderv1.SelfTradePrevention_SELF_TRADE_PREVENTION_CANCEL_MAKER ||
		resp.PriceInt != 6312345 ||
		resp.QuantityInt != 123450 ||
		resp.RemainingQty != 123450 {
		t.Fatalf("response = %+v", resp)
	}
	if producer.messages != 1 {
		t.Fatalf("published messages = %d, want 1", producer.messages)
	}
}

func TestSubmitLimitOrderUsesIDGenerator(t *testing.T) {
	validator := order.NewValidator(
		fakeSymbolProvider{symbol: testSymbol()},
		order.WithIDGenerator(fakeIDGenerator{id: 9001}),
	)
	client, cleanup := newTestClient(t, order.NewSubmitter(validator, &recordingProducer{}))
	defer cleanup()

	resp, err := client.SubmitLimitOrder(context.Background(), &orderv1.SubmitLimitOrderRequest{
		UserId:   42,
		Symbol:   "BTC-USDT",
		Side:     orderv1.Side_SIDE_SELL,
		Price:    "63123.45",
		Quantity: "0.00123450",
	})
	if err != nil {
		t.Fatalf("SubmitLimitOrder() error = %v", err)
	}
	if resp.OrderId != 9001 || resp.Side != orderv1.Side_SIDE_SELL {
		t.Fatalf("response = %+v, want generated sell order", resp)
	}
}

func TestCancelOrder(t *testing.T) {
	producer := &recordingProducer{}
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{symbol: testSymbol()}),
		producer,
	))
	defer cleanup()

	resp, err := client.CancelOrder(context.Background(), &orderv1.CancelOrderRequest{
		UserId:         42,
		AccountGroupId: 9001,
		OrderId:        1001,
		Symbol:         "BTC-USDT",
	})
	if err != nil {
		t.Fatalf("CancelOrder() error = %v", err)
	}
	if resp.OrderId != 1001 || resp.Symbol != "BTC-USDT" || resp.AccountGroupId != 9001 || resp.Status != "ACCEPTED" {
		t.Fatalf("response = %+v", resp)
	}
	if producer.messages != 1 {
		t.Fatalf("published messages = %d, want 1", producer.messages)
	}
}

func TestAmendLimitOrder(t *testing.T) {
	producer := &recordingProducer{}
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{symbol: testSymbol()}),
		producer,
	))
	defer cleanup()

	resp, err := client.AmendLimitOrder(context.Background(), &orderv1.AmendLimitOrderRequest{
		UserId:         42,
		AccountGroupId: 9001,
		OrderId:        1001,
		Symbol:         "BTC-USDT",
		Price:          "63123.45",
		Quantity:       "0.00123450",
	})
	if err != nil {
		t.Fatalf("AmendLimitOrder() error = %v", err)
	}
	if resp.OrderId != 1001 ||
		resp.Symbol != "BTC-USDT" ||
		resp.AccountGroupId != 9001 ||
		resp.PriceInt != 6312345 ||
		resp.QuantityInt != 123450 ||
		resp.Status != "ACCEPTED" {
		t.Fatalf("response = %+v", resp)
	}
	if producer.messages != 1 {
		t.Fatalf("published messages = %d, want 1", producer.messages)
	}
}

func TestSubmitLimitOrderRejectsInvalidSide(t *testing.T) {
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{symbol: testSymbol()}),
		&recordingProducer{},
	))
	defer cleanup()

	_, err := client.SubmitLimitOrder(context.Background(), &orderv1.SubmitLimitOrderRequest{
		UserId:   42,
		OrderId:  1001,
		Symbol:   "BTC-USDT",
		Side:     orderv1.Side_SIDE_UNSPECIFIED,
		Price:    "63123.45",
		Quantity: "0.00123450",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("SubmitLimitOrder() error = %v, want InvalidArgument", err)
	}
}

func TestSubmitLimitOrderMapsDependencyErrors(t *testing.T) {
	providerErr := errors.New("symbol store unavailable")
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{err: providerErr}),
		&recordingProducer{},
	))
	defer cleanup()

	_, err := client.SubmitLimitOrder(context.Background(), &orderv1.SubmitLimitOrderRequest{
		UserId:   42,
		OrderId:  1001,
		Symbol:   "BTC-USDT",
		Side:     orderv1.Side_SIDE_BUY,
		Price:    "63123.45",
		Quantity: "0.00123450",
	})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("SubmitLimitOrder() error = %v, want Unavailable", err)
	}
}

func TestSubmitLimitOrderMapsProducerErrors(t *testing.T) {
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{symbol: testSymbol()}),
		&recordingProducer{err: errors.New("kafka unavailable")},
	))
	defer cleanup()

	_, err := client.SubmitLimitOrder(context.Background(), &orderv1.SubmitLimitOrderRequest{
		UserId:   42,
		OrderId:  1001,
		Symbol:   "BTC-USDT",
		Side:     orderv1.Side_SIDE_BUY,
		Price:    "63123.45",
		Quantity: "0.00123450",
	})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("SubmitLimitOrder() error = %v, want Unavailable", err)
	}
}

func TestSubmitLimitOrderMapsRateLimit(t *testing.T) {
	client, cleanup := newTestClient(t, order.NewSubmitter(
		order.NewValidator(fakeSymbolProvider{symbol: testSymbol()}),
		&recordingProducer{},
		order.WithLimiter(rejectingLimiter{}),
	))
	defer cleanup()

	_, err := client.SubmitLimitOrder(context.Background(), &orderv1.SubmitLimitOrderRequest{
		UserId:   42,
		OrderId:  1001,
		Symbol:   "BTC-USDT",
		Side:     orderv1.Side_SIDE_BUY,
		Price:    "63123.45",
		Quantity: "0.00123450",
	})
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("SubmitLimitOrder() error = %v, want ResourceExhausted", err)
	}
}

func newTestClient(t *testing.T, submitter *order.Submitter) (orderv1.OrderServiceClient, func()) {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(server, ordergrpc.NewServer(submitter))

	go func() {
		if err := server.Serve(listener); err != nil {
			t.Errorf("Serve() error = %v", err)
		}
	}()

	dialer := func(context.Context, string) (net.Conn, error) {
		return listener.Dial()
	}
	conn, err := grpc.DialContext(
		context.Background(),
		"bufnet",
		grpc.WithContextDialer(dialer),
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
	return orderv1.NewOrderServiceClient(conn), cleanup
}

func testSymbol() symbolrules.Symbol {
	return symbolrules.Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   5,
		LotSize:    10,
		Status:     symbolrules.StatusTrading,
	}
}
