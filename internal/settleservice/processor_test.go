package settleservice

import (
	"context"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/settle"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

type fakeSymbolProvider struct {
	rule symbolrules.Symbol
	err  error
}

type fakeFeeProvider struct {
	schedules map[settle.LiquidityRole]settle.FeeSchedule
	requests  []FeeScheduleRequest
	err       error
}

func (p fakeSymbolProvider) GetSymbol(_ context.Context, code string) (symbolrules.Symbol, error) {
	if p.err != nil {
		return symbolrules.Symbol{}, p.err
	}
	if code != p.rule.Code {
		return symbolrules.Symbol{}, ErrSymbolMismatch
	}
	return p.rule, nil
}

func (p *fakeFeeProvider) FeeSchedule(_ context.Context, req FeeScheduleRequest) (settle.FeeSchedule, error) {
	if p.err != nil {
		return settle.FeeSchedule{}, p.err
	}
	p.requests = append(p.requests, req)
	return p.schedules[req.Role], nil
}

func TestNewProcessorFromProvider(t *testing.T) {
	processor, err := NewProcessorFromProvider(context.Background(), "BTC-USDT", fakeSymbolProvider{rule: testSymbol()})
	if err != nil {
		t.Fatalf("NewProcessorFromProvider() error = %v", err)
	}

	plan, err := processor.ProcessMatchResult(context.Background(), validMatchResult())
	if err != nil {
		t.Fatalf("ProcessMatchResult() error = %v", err)
	}
	if plan.DealID != 9001 || plan.QuoteAmount != "200" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestNewProcessorFromProviderPropagatesProviderError(t *testing.T) {
	providerErr := errors.New("symbol store unavailable")
	_, err := NewProcessorFromProvider(context.Background(), "BTC-USDT", fakeSymbolProvider{err: providerErr})
	if !errors.Is(err, providerErr) {
		t.Fatalf("NewProcessorFromProvider() error = %v, want provider error", err)
	}
}

func TestProcessorRejectsOtherSymbols(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	result := validMatchResult()
	result.Symbol = "ETH-USDT"

	_, err = processor.ProcessMatchResult(context.Background(), result)
	if !errors.Is(err, ErrSymbolMismatch) {
		t.Fatalf("ProcessMatchResult() error = %v, want ErrSymbolMismatch", err)
	}
}

func TestProcessorPlansSettlement(t *testing.T) {
	processor, err := NewProcessor("BTC-USDT", testSymbol())
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}

	plan, err := processor.ProcessMatchResult(context.Background(), validMatchResult())
	if err != nil {
		t.Fatalf("ProcessMatchResult() error = %v", err)
	}

	if plan.DealID != 9001 || plan.Symbol != "BTC-USDT" || plan.QuoteAmount != "200" {
		t.Fatalf("plan = %+v", plan)
	}
	want := []settle.BalanceMutation{
		{OrderID: 1002, Asset: "USDT", Type: settle.MutationReleaseFrozen, Amount: "200"},
		{OrderID: 1002, Asset: "USDT", Type: settle.MutationDebitAvailable, Amount: "200"},
		{OrderID: 1002, Asset: "BTC", Type: settle.MutationCreditAvailable, Amount: "2"},
		{OrderID: 1001, Asset: "USDT", Type: settle.MutationCreditAvailable, Amount: "200"},
	}
	if len(plan.Mutations) != len(want) {
		t.Fatalf("mutations len = %d, want %d", len(plan.Mutations), len(want))
	}
	for i := range want {
		if plan.Mutations[i] != want[i] {
			t.Fatalf("mutation[%d] = %+v, want %+v", i, plan.Mutations[i], want[i])
		}
	}
}

func TestProcessorPlansSettlementWithFeeProvider(t *testing.T) {
	feeProvider := &fakeFeeProvider{schedules: map[settle.LiquidityRole]settle.FeeSchedule{
		settle.LiquidityRoleTaker: {Symbol: "BTC-USDT", Role: settle.LiquidityRoleTaker, FeeAssetMode: settle.FeeAssetQuote, RateBps: 100},
		settle.LiquidityRoleMaker: {Symbol: "BTC-USDT", Role: settle.LiquidityRoleMaker, FeeAssetMode: settle.FeeAssetQuote, RateBps: 0, RebateBps: 50},
	}}
	processor, err := NewProcessor("BTC-USDT", testSymbol(), WithFeeScheduleProvider(feeProvider))
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}

	plan, err := processor.ProcessMatchResult(context.Background(), validMatchResult())
	if err != nil {
		t.Fatalf("ProcessMatchResult() error = %v", err)
	}
	if len(feeProvider.requests) != 2 {
		t.Fatalf("fee provider requests = %d, want 2", len(feeProvider.requests))
	}
	if feeProvider.requests[0].OrderID != 1002 || feeProvider.requests[0].Role != settle.LiquidityRoleTaker {
		t.Fatalf("taker fee request = %+v", feeProvider.requests[0])
	}
	if feeProvider.requests[1].OrderID != 1001 || feeProvider.requests[1].Role != settle.LiquidityRoleMaker {
		t.Fatalf("maker fee request = %+v", feeProvider.requests[1])
	}
	if len(plan.Fees) != 2 || plan.Fees[0].Amount != "2" || plan.Fees[1].RebateAmount != "1" {
		t.Fatalf("fees = %+v, want taker fee 2 and maker rebate 1", plan.Fees)
	}
}

func testSymbol() symbolrules.Symbol {
	return symbolrules.Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   1,
		LotSize:    1,
		Status:     symbolrules.StatusTrading,
	}
}

func validMatchResult() messaging.MatchResult {
	return messaging.MatchResult{
		EventID:      "deal:9001",
		EventType:    messaging.EventMatchResult,
		DealID:       9001,
		Symbol:       "BTC-USDT",
		TakerOrderID: 1002,
		MakerOrderID: 1001,
		Price:        100,
		Quantity:     2,
	}
}
