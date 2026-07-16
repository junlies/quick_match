package settlepersist

import (
	"context"
	"testing"

	"github.com/summer/quick_match/internal/settle"
)

func BenchmarkStoreApplyPlan(b *testing.B) {
	db := openTestDB(b)
	seedBalance(b, db, 10, "USDT", "1000000000000000000", "1000000000000000000")
	seedBalance(b, db, 10, "BTC", "0", "0")
	seedBalance(b, db, 20, "USDT", "0", "0")

	store := NewStore(db, ownerProvider{1002: 10, 1001: 20})
	ctx := context.Background()
	plan := validPlan()
	plan.QuoteAmount = "1"
	plan.Mutations = []settle.BalanceMutation{
		{OrderID: 1002, Asset: "USDT", Type: settle.MutationReleaseFrozen, Amount: "1"},
		{OrderID: 1002, Asset: "USDT", Type: settle.MutationDebitAvailable, Amount: "1"},
		{OrderID: 1002, Asset: "BTC", Type: settle.MutationCreditAvailable, Amount: "1"},
		{OrderID: 1001, Asset: "USDT", Type: settle.MutationCreditAvailable, Amount: "1"},
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		plan.DealID = int64(i + 1)
		if err := store.ApplyPlan(ctx, plan); err != nil {
			b.Fatalf("ApplyPlan() error = %v", err)
		}
	}
}
