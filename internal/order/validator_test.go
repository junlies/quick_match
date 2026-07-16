package order

import (
	"context"
	"errors"
	"testing"

	symbolrules "github.com/summer/quick_match/internal/symbol"
)

type fakeSymbolProvider struct {
	symbols map[string]symbolrules.Symbol
	err     error
	calls   []string
}

type fakeIDGenerator struct {
	id  int64
	err error
}

func (g fakeIDGenerator) NextID() (int64, error) {
	if g.err != nil {
		return 0, g.err
	}
	return g.id, nil
}

func (p *fakeSymbolProvider) GetSymbol(_ context.Context, code string) (symbolrules.Symbol, error) {
	p.calls = append(p.calls, code)
	if p.err != nil {
		return symbolrules.Symbol{}, p.err
	}

	rule, ok := p.symbols[code]
	if !ok {
		return symbolrules.Symbol{}, ErrSymbolUnavailable
	}

	return rule, nil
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

func testProvider(rule symbolrules.Symbol) *fakeSymbolProvider {
	return &fakeSymbolProvider{symbols: map[string]symbolrules.Symbol{rule.Code: rule}}
}

func validRequest() SubmitRequest {
	return SubmitRequest{
		UserID:   42,
		OrderID:  1001,
		Symbol:   "BTC-USDT",
		Side:     SideBuy,
		Price:    "63123.45",
		Quantity: "0.00123450",
	}
}

func TestNormalizeLimitOrder(t *testing.T) {
	provider := testProvider(testSymbol())
	validator := NewValidator(provider)

	order, err := validator.NormalizeLimitOrder(context.Background(), validRequest())
	if err != nil {
		t.Fatalf("NormalizeLimitOrder() error = %v", err)
	}

	if len(provider.calls) != 1 || provider.calls[0] != "BTC-USDT" {
		t.Fatalf("provider calls = %v, want [BTC-USDT]", provider.calls)
	}
	if order.ID != 1001 ||
		order.UserID != 42 ||
		order.AccountGroupID != 0 ||
		order.Symbol != "BTC-USDT" ||
		order.Side != SideBuy ||
		order.TimeInForce != TimeInForceGTC ||
		order.PostOnly ||
		order.SelfTradePrevention != SelfTradePreventionCancelTaker ||
		order.Price != 6312345 ||
		order.Quantity != 123450 ||
		order.RemainingQty != 123450 {
		t.Fatalf("normalized order = %+v", order)
	}
}

func TestNormalizeLimitOrderAcceptsAccountGroupID(t *testing.T) {
	req := validRequest()
	req.AccountGroupID = 9001

	order, err := NewValidator(testProvider(testSymbol())).NormalizeLimitOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("NormalizeLimitOrder() error = %v", err)
	}
	if order.AccountGroupID != 9001 {
		t.Fatalf("account group id = %d, want 9001", order.AccountGroupID)
	}
}

func TestNormalizeLimitOrderAcceptsSelfTradePrevention(t *testing.T) {
	req := validRequest()
	req.SelfTradePrevention = SelfTradePreventionCancelMaker

	order, err := NewValidator(testProvider(testSymbol())).NormalizeLimitOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("NormalizeLimitOrder() error = %v", err)
	}
	if order.SelfTradePrevention != SelfTradePreventionCancelMaker {
		t.Fatalf("STP = %s, want %s", order.SelfTradePrevention, SelfTradePreventionCancelMaker)
	}
}

func TestNormalizeLimitOrderAcceptsPostOnly(t *testing.T) {
	req := validRequest()
	req.PostOnly = true

	order, err := NewValidator(testProvider(testSymbol())).NormalizeLimitOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("NormalizeLimitOrder() error = %v", err)
	}
	if !order.PostOnly {
		t.Fatalf("post only = false, want true")
	}
}

func TestNormalizeLimitOrderAcceptsTimeInForce(t *testing.T) {
	req := validRequest()
	req.TimeInForce = TimeInForceIOC

	order, err := NewValidator(testProvider(testSymbol())).NormalizeLimitOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("NormalizeLimitOrder() error = %v", err)
	}
	if order.TimeInForce != TimeInForceIOC {
		t.Fatalf("time in force = %s, want %s", order.TimeInForce, TimeInForceIOC)
	}
}

func TestNormalizeLimitOrderRejectsUnavailableSymbolStatus(t *testing.T) {
	for _, status := range []symbolrules.Status{symbolrules.StatusPaused, symbolrules.StatusDelisted} {
		rule := testSymbol()
		rule.Status = status

		_, err := NewValidator(testProvider(rule)).NormalizeLimitOrder(context.Background(), validRequest())
		if !errors.Is(err, ErrSymbolUnavailable) {
			t.Fatalf("status %s error = %v, want ErrSymbolUnavailable", status, err)
		}
	}
}

func TestNormalizeLimitOrderRejectsInvalidRequest(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(SubmitRequest) SubmitRequest
	}{
		{name: "zero user id", mutate: func(req SubmitRequest) SubmitRequest { req.UserID = 0; return req }},
		{name: "empty symbol", mutate: func(req SubmitRequest) SubmitRequest { req.Symbol = ""; return req }},
		{name: "invalid side", mutate: func(req SubmitRequest) SubmitRequest { req.Side = "ASK"; return req }},
		{name: "negative account group", mutate: func(req SubmitRequest) SubmitRequest { req.AccountGroupID = -1; return req }},
		{name: "invalid time in force", mutate: func(req SubmitRequest) SubmitRequest { req.TimeInForce = "DAY"; return req }},
		{name: "invalid self trade prevention", mutate: func(req SubmitRequest) SubmitRequest { req.SelfTradePrevention = "CANCEL_NONE"; return req }},
		{name: "empty price", mutate: func(req SubmitRequest) SubmitRequest { req.Price = ""; return req }},
		{name: "empty quantity", mutate: func(req SubmitRequest) SubmitRequest { req.Quantity = ""; return req }},
	}

	validator := NewValidator(testProvider(testSymbol()))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := validator.NormalizeLimitOrder(context.Background(), tt.mutate(validRequest()))
			if !errors.Is(err, ErrInvalidOrder) {
				t.Fatalf("NormalizeLimitOrder() error = %v, want ErrInvalidOrder", err)
			}
		})
	}
}

func TestNormalizeLimitOrderRejectsPriceOutsideBand(t *testing.T) {
	rule := testSymbol()
	rule.PriceLimitLow = 6000000
	rule.PriceLimitHigh = 7000000

	req := validRequest()
	req.Price = "50000.00"
	_, err := NewValidator(testProvider(rule)).NormalizeLimitOrder(context.Background(), req)
	if !errors.Is(err, symbolrules.ErrPrecision) {
		t.Fatalf("NormalizeLimitOrder() low price error = %v, want ErrPrecision", err)
	}

	req.Price = "80000.00"
	_, err = NewValidator(testProvider(rule)).NormalizeLimitOrder(context.Background(), req)
	if !errors.Is(err, symbolrules.ErrPrecision) {
		t.Fatalf("NormalizeLimitOrder() high price error = %v, want ErrPrecision", err)
	}
}

func TestNormalizeLimitOrderUsesIDGeneratorWhenOrderIDIsZero(t *testing.T) {
	req := validRequest()
	req.OrderID = 0
	validator := NewValidator(testProvider(testSymbol()), WithIDGenerator(fakeIDGenerator{id: 9001}))

	order, err := validator.NormalizeLimitOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("NormalizeLimitOrder() error = %v", err)
	}
	if order.ID != 9001 {
		t.Fatalf("order ID = %d, want 9001", order.ID)
	}
}

func TestNormalizeLimitOrderRejectsZeroOrderIDWithoutGenerator(t *testing.T) {
	req := validRequest()
	req.OrderID = 0

	_, err := NewValidator(testProvider(testSymbol())).NormalizeLimitOrder(context.Background(), req)
	if !errors.Is(err, ErrInvalidOrder) {
		t.Fatalf("NormalizeLimitOrder() error = %v, want ErrInvalidOrder", err)
	}
}

func TestNormalizeLimitOrderWrapsIDGeneratorError(t *testing.T) {
	req := validRequest()
	req.OrderID = 0
	generatorErr := errors.New("id service unavailable")
	validator := NewValidator(testProvider(testSymbol()), WithIDGenerator(fakeIDGenerator{err: generatorErr}))

	_, err := validator.NormalizeLimitOrder(context.Background(), req)
	if !errors.Is(err, generatorErr) {
		t.Fatalf("NormalizeLimitOrder() error = %v, want generator error", err)
	}
	if !errors.Is(err, ErrIDGenerator) {
		t.Fatalf("NormalizeLimitOrder() error = %v, want ErrIDGenerator wrapper", err)
	}
}

func TestNormalizeLimitOrderRejectsPrecisionViolations(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(SubmitRequest) SubmitRequest
		target error
	}{
		{name: "price decimal precision", mutate: func(req SubmitRequest) SubmitRequest { req.Price = "1.001"; return req }, target: symbolrules.ErrInvalidDecimal},
		{name: "quantity decimal precision", mutate: func(req SubmitRequest) SubmitRequest { req.Quantity = "0.000000001"; return req }, target: symbolrules.ErrInvalidDecimal},
		{name: "price tick", mutate: func(req SubmitRequest) SubmitRequest { req.Price = "1.01"; return req }, target: symbolrules.ErrPrecision},
		{name: "quantity lot", mutate: func(req SubmitRequest) SubmitRequest { req.Quantity = "0.00000001"; return req }, target: symbolrules.ErrPrecision},
	}

	validator := NewValidator(testProvider(testSymbol()))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := validator.NormalizeLimitOrder(context.Background(), tt.mutate(validRequest()))
			if !errors.Is(err, tt.target) {
				t.Fatalf("NormalizeLimitOrder() error = %v, want %v", err, tt.target)
			}
		})
	}
}

func TestNormalizeLimitOrderRejectsQuantityBounds(t *testing.T) {
	tests := []struct {
		name      string
		quant     string
		configure func(symbolrules.Symbol) symbolrules.Symbol
	}{
		{
			name:  "below min order quantity",
			quant: "0.00123450",
			configure: func(rule symbolrules.Symbol) symbolrules.Symbol {
				rule.MinOrderQty = 123460
				return rule
			},
		},
		{
			name:  "above max order quantity",
			quant: "0.00123450",
			configure: func(rule symbolrules.Symbol) symbolrules.Symbol {
				rule.MaxOrderQty = 123440
				return rule
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validRequest()
			req.Quantity = tt.quant
			_, err := NewValidator(testProvider(tt.configure(testSymbol()))).NormalizeLimitOrder(context.Background(), req)
			if !errors.Is(err, symbolrules.ErrPrecision) {
				t.Fatalf("NormalizeLimitOrder() error = %v, want ErrPrecision", err)
			}
		})
	}
}

func TestNormalizeLimitOrderRejectsNotionalBounds(t *testing.T) {
	base := testSymbol()
	req := validRequest()
	price, err := base.ParsePrice(req.Price)
	if err != nil {
		t.Fatalf("ParsePrice() error = %v", err)
	}
	quantity, err := base.ParseQty(req.Quantity)
	if err != nil {
		t.Fatalf("ParseQty() error = %v", err)
	}
	notional, err := base.Notional(price, quantity)
	if err != nil {
		t.Fatalf("Notional() error = %v", err)
	}

	tests := []struct {
		name      string
		configure func(symbolrules.Symbol) symbolrules.Symbol
	}{
		{
			name: "below min notional",
			configure: func(rule symbolrules.Symbol) symbolrules.Symbol {
				rule.MinNotional = notional.Int64() + 1
				return rule
			},
		},
		{
			name: "above max notional",
			configure: func(rule symbolrules.Symbol) symbolrules.Symbol {
				rule.MaxNotional = notional.Int64() - 1
				return rule
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewValidator(testProvider(tt.configure(testSymbol()))).NormalizeLimitOrder(context.Background(), req)
			if !errors.Is(err, symbolrules.ErrPrecision) {
				t.Fatalf("NormalizeLimitOrder() error = %v, want ErrPrecision", err)
			}
		})
	}
}

func TestNormalizeLimitOrderPropagatesProviderError(t *testing.T) {
	providerErr := errors.New("store unavailable")
	validator := NewValidator(&fakeSymbolProvider{err: providerErr})

	_, err := validator.NormalizeLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, providerErr) {
		t.Fatalf("NormalizeLimitOrder() error = %v, want provider error", err)
	}
	if !errors.Is(err, ErrSymbolProvider) {
		t.Fatalf("NormalizeLimitOrder() error = %v, want ErrSymbolProvider wrapper", err)
	}
}

func TestNormalizeLimitOrderRejectsMissingProvider(t *testing.T) {
	_, err := NewValidator(nil).NormalizeLimitOrder(context.Background(), validRequest())
	if !errors.Is(err, ErrSymbolProvider) {
		t.Fatalf("NormalizeLimitOrder() error = %v, want ErrSymbolProvider", err)
	}
}
