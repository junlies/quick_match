package settle

import (
	"errors"
	"math"
	"math/big"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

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

func testMatchResult() messaging.MatchResult {
	return messaging.MatchResult{
		EventID:      "evt-1",
		EventType:    messaging.EventMatchResult,
		DealID:       100,
		Symbol:       "BTC-USDT",
		TakerOrderID: 200,
		MakerOrderID: 201,
		Price:        6312345,
		Quantity:     123450,
	}
}

func TestPlanSettlement(t *testing.T) {
	plan, err := PlanSettlement(testMatchResult(), testSymbol())
	if err != nil {
		t.Fatalf("PlanSettlement() error = %v", err)
	}

	wantQuote := new(big.Int).Mul(big.NewInt(6312345), big.NewInt(123450)).String()
	if plan.DealID != 100 || plan.Symbol != "BTC-USDT" || plan.QuoteAmount != wantQuote {
		t.Fatalf("plan = %+v, want deal/symbol/quote amount", plan)
	}
	if len(plan.Mutations) != 4 {
		t.Fatalf("mutations len = %d, want 4", len(plan.Mutations))
	}

	want := []BalanceMutation{
		{OrderID: 200, Asset: "USDT", Type: MutationReleaseFrozen, Amount: wantQuote},
		{OrderID: 200, Asset: "USDT", Type: MutationDebitAvailable, Amount: wantQuote},
		{OrderID: 200, Asset: "BTC", Type: MutationCreditAvailable, Amount: "123450"},
		{OrderID: 201, Asset: "USDT", Type: MutationCreditAvailable, Amount: wantQuote},
	}
	for i := range want {
		if plan.Mutations[i] != want[i] {
			t.Fatalf("mutation[%d] = %+v, want %+v", i, plan.Mutations[i], want[i])
		}
	}
}

func TestPlanSettlementRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(messaging.MatchResult) messaging.MatchResult
	}{
		{name: "zero deal id", mutate: func(r messaging.MatchResult) messaging.MatchResult { r.DealID = 0; return r }},
		{name: "zero taker order id", mutate: func(r messaging.MatchResult) messaging.MatchResult { r.TakerOrderID = 0; return r }},
		{name: "zero maker order id", mutate: func(r messaging.MatchResult) messaging.MatchResult { r.MakerOrderID = 0; return r }},
		{name: "zero price", mutate: func(r messaging.MatchResult) messaging.MatchResult { r.Price = 0; return r }},
		{name: "zero quantity", mutate: func(r messaging.MatchResult) messaging.MatchResult { r.Quantity = 0; return r }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := PlanSettlement(tt.mutate(testMatchResult()), testSymbol())
			if !errors.Is(err, ErrInvalidSettlement) {
				t.Fatalf("PlanSettlement() error = %v, want ErrInvalidSettlement", err)
			}
		})
	}
}

func TestPlanSettlementRejectsSymbolMismatch(t *testing.T) {
	rule := testSymbol()
	rule.Code = "ETH-USDT"

	_, err := PlanSettlement(testMatchResult(), rule)
	if !errors.Is(err, ErrSymbolMismatch) {
		t.Fatalf("PlanSettlement() error = %v, want ErrSymbolMismatch", err)
	}
}

func TestPlanSettlementUsesBigIntQuoteAmount(t *testing.T) {
	result := testMatchResult()
	result.Price = math.MaxInt64
	result.Quantity = math.MaxInt64

	plan, err := PlanSettlement(result, testSymbol())
	if err != nil {
		t.Fatalf("PlanSettlement() error = %v", err)
	}

	want := new(big.Int).Mul(big.NewInt(math.MaxInt64), big.NewInt(math.MaxInt64)).String()
	if plan.QuoteAmount != want {
		t.Fatalf("quote amount = %s, want %s", plan.QuoteAmount, want)
	}
}

func TestPlanSettlementWithFees(t *testing.T) {
	result := testMatchResult()
	result.CreatedAtMillis = 5000
	plan, err := PlanSettlementWithFees(result, testSymbol(), FeeSchedules{
		Taker: FeeSchedule{
			Symbol:         "BTC-USDT",
			UserTier:       "VIP1",
			Role:           LiquidityRoleTaker,
			FeeAssetMode:   FeeAssetQuote,
			RateBps:        10,
			MinFee:         "100",
			FeePrecision:   "10",
			StartsAtMillis: 4000,
			EndsAtMillis:   6000,
		},
		Maker: FeeSchedule{
			Symbol:       "BTC-USDT",
			UserTier:     "VIP2",
			Role:         LiquidityRoleMaker,
			FeeAssetMode: FeeAssetBase,
			RateBps:      0,
			RebateBps:    5,
		},
	})
	if err != nil {
		t.Fatalf("PlanSettlementWithFees() error = %v", err)
	}
	if len(plan.Fees) != 2 {
		t.Fatalf("fees len = %d, want 2", len(plan.Fees))
	}

	wantTakerFee := new(big.Int).Mul(big.NewInt(6312345), big.NewInt(123450))
	wantTakerFee.Mul(wantTakerFee, big.NewInt(10))
	wantTakerFee = ceilDiv(wantTakerFee, big.NewInt(10000))
	wantTakerFee = roundUpToStep(wantTakerFee, big.NewInt(10))
	if plan.Fees[0].OrderID != 200 ||
		plan.Fees[0].Role != LiquidityRoleTaker ||
		plan.Fees[0].UserTier != "VIP1" ||
		plan.Fees[0].Asset != "USDT" ||
		plan.Fees[0].Amount != wantTakerFee.String() ||
		plan.Fees[0].RebateAmount != "0" {
		t.Fatalf("taker fee = %+v, want amount %s", plan.Fees[0], wantTakerFee)
	}
	if plan.Fees[1].OrderID != 201 ||
		plan.Fees[1].Role != LiquidityRoleMaker ||
		plan.Fees[1].UserTier != "VIP2" ||
		plan.Fees[1].Asset != "BTC" ||
		plan.Fees[1].Amount != "0" ||
		plan.Fees[1].RebateAmount != "62" {
		t.Fatalf("maker fee = %+v, want zero fee and rebate 62", plan.Fees[1])
	}
}

func TestPlanSettlementWithPlatformFeeAsset(t *testing.T) {
	plan, err := PlanSettlementWithFees(testMatchResult(), testSymbol(), FeeSchedules{
		Taker: FeeSchedule{
			Role:         LiquidityRoleTaker,
			FeeAssetMode: FeeAssetPlatform,
			FeeAsset:     "QMX",
			RateBps:      1,
		},
	})
	if err != nil {
		t.Fatalf("PlanSettlementWithFees() error = %v", err)
	}
	if len(plan.Fees) != 1 || plan.Fees[0].Asset != "QMX" {
		t.Fatalf("fees = %+v, want platform asset QMX", plan.Fees)
	}
}

func TestPlanSettlementWithFeesRejectsInactiveSchedule(t *testing.T) {
	result := testMatchResult()
	result.CreatedAtMillis = 3000
	_, err := PlanSettlementWithFees(result, testSymbol(), FeeSchedules{
		Taker: FeeSchedule{Role: LiquidityRoleTaker, FeeAssetMode: FeeAssetQuote, RateBps: 1, StartsAtMillis: 4000},
	})
	if !errors.Is(err, ErrInvalidSettlement) {
		t.Fatalf("PlanSettlementWithFees() error = %v, want ErrInvalidSettlement", err)
	}
}
