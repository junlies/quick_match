package settle

import (
	"testing"

	"github.com/summer/quick_match/internal/messaging"
	symbolrules "github.com/summer/quick_match/internal/symbol"
)

func BenchmarkPlanSettlement(b *testing.B) {
	rule := symbolrules.Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   1,
		LotSize:    1,
		Status:     symbolrules.StatusTrading,
	}
	result := messaging.MatchResult{
		EventID:      "deal:1",
		EventType:    messaging.EventMatchResult,
		DealID:       1,
		Symbol:       "BTC-USDT",
		TakerOrderID: 1002,
		MakerOrderID: 1001,
		Price:        6312345,
		Quantity:     123450,
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		result.DealID = int64(i + 1)
		if _, err := PlanSettlement(result, rule); err != nil {
			b.Fatalf("PlanSettlement() error = %v", err)
		}
	}
}
