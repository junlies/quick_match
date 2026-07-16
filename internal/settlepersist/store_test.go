package settlepersist

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/settle"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type ownerProvider map[int64]int64

func (p ownerProvider) UserIDForOrder(_ context.Context, orderID int64) (int64, error) {
	userID, ok := p[orderID]
	if !ok {
		return 0, ErrOrderOwnerNotFound
	}
	return userID, nil
}

func TestStoreAppliesSettlementPlan(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 10, "USDT", "1000", "200")
	seedBalance(t, db, 10, "BTC", "0", "0")
	seedBalance(t, db, 20, "USDT", "0", "0")

	store := NewStore(db, ownerProvider{1002: 10, 1001: 20}, WithClock(func() time.Time {
		return time.UnixMilli(1234)
	}))
	err := store.ApplyPlan(context.Background(), validPlan())
	if err != nil {
		t.Fatalf("ApplyPlan() error = %v", err)
	}

	assertBalance(t, db, 10, "USDT", "1000", "0")
	assertBalance(t, db, 10, "BTC", "2", "0")
	assertBalance(t, db, 20, "USDT", "200", "0")
	assertLedgerCount(t, db, 4)
	assertSettlementLedger(t, db, "settlement:9001:order:1002:USDT:RELEASE_FROZEN", model.LedgerTypeRelease, "1000", "1200", "200", "0")
	assertSettlementLedger(t, db, "settlement:9001:order:1002:USDT:DEBIT_AVAILABLE", model.LedgerTypeDebit, "1200", "1000", "0", "0")
	assertSettlementLedger(t, db, "settlement:9001:order:1002:BTC:CREDIT_AVAILABLE", model.LedgerTypeCredit, "0", "2", "0", "0")

	var processed model.ProcessedSettlement
	if err := db.First(&processed, "deal_id = ?", 9001).Error; err != nil {
		t.Fatalf("processed First() error = %v", err)
	}
	if processed.Symbol != "BTC-USDT" || !processed.CreatedAt.Equal(time.UnixMilli(1234)) {
		t.Fatalf("processed = %+v", processed)
	}
}

func TestStoreApplyPlanIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 10, "USDT", "1000", "200")
	seedBalance(t, db, 10, "BTC", "0", "0")
	seedBalance(t, db, 20, "USDT", "0", "0")

	store := NewStore(db, ownerProvider{1002: 10, 1001: 20})
	if err := store.ApplyPlan(context.Background(), validPlan()); err != nil {
		t.Fatalf("first ApplyPlan() error = %v", err)
	}
	if err := store.ApplyPlan(context.Background(), validPlan()); err != nil {
		t.Fatalf("duplicate ApplyPlan() error = %v", err)
	}

	assertBalance(t, db, 10, "USDT", "1000", "0")
	assertBalance(t, db, 10, "BTC", "2", "0")
	assertBalance(t, db, 20, "USDT", "200", "0")
	assertLedgerCount(t, db, 4)
}

func TestStorePersistsFeeRecords(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 10, "USDT", "1000", "200")
	seedBalance(t, db, 10, "BTC", "0", "0")
	seedBalance(t, db, 20, "USDT", "0", "0")

	plan := validPlan()
	plan.Fees = []settle.FeeLine{
		{DealID: 9001, OrderID: 1002, Symbol: "BTC-USDT", Role: settle.LiquidityRoleTaker, UserTier: "VIP1", Asset: "USDT", Amount: "1", RebateAmount: "0"},
		{DealID: 9001, OrderID: 1001, Symbol: "BTC-USDT", Role: settle.LiquidityRoleMaker, UserTier: "VIP2", Asset: "USDT", Amount: "0", RebateAmount: "1"},
	}
	store := NewStore(db, ownerProvider{1002: 10, 1001: 20}, WithClock(func() time.Time {
		return time.UnixMilli(1234)
	}))

	if err := store.ApplyPlan(context.Background(), plan); err != nil {
		t.Fatalf("ApplyPlan() error = %v", err)
	}

	var records []model.FeeRecord
	if err := db.Order("order_id DESC").Find(&records, "deal_id = ?", 9001).Error; err != nil {
		t.Fatalf("FeeRecord Find() error = %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("fee records len = %d, want 2", len(records))
	}
	if records[0].OrderID != 1002 || records[0].UserID != 10 || records[0].Role != "TAKER" || records[0].Amount != "1" {
		t.Fatalf("taker fee record = %+v", records[0])
	}
	if records[1].OrderID != 1001 || records[1].UserID != 20 || records[1].Role != "MAKER" || records[1].RebateAmount != "1" {
		t.Fatalf("maker fee record = %+v", records[1])
	}
	assertSettlementLedger(t, db, "fee:9001:order:1002:TAKER:fee", model.LedgerTypeFee, "0", "0", "0", "0")
	assertSettlementLedger(t, db, "fee:9001:order:1001:MAKER:rebate", model.LedgerTypeRebate, "0", "0", "0", "0")
}

func TestStoreAppliesLargeIntegerAmounts(t *testing.T) {
	db := openTestDB(t)
	large := "85070591730234615847396907784232501249"
	seedBalance(t, db, 20, "USDT", "0", "0")

	store := NewStore(db, ownerProvider{1001: 20})
	err := store.ApplyPlan(context.Background(), settle.Plan{
		DealID: 9002,
		Symbol: "BTC-USDT",
		Mutations: []settle.BalanceMutation{
			{OrderID: 1001, Asset: "USDT", Type: settle.MutationCreditAvailable, Amount: large},
		},
	})
	if err != nil {
		t.Fatalf("ApplyPlan() error = %v", err)
	}
	assertBalance(t, db, 20, "USDT", large, "0")
}

func TestStoreRejectsInsufficientBalance(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 10, "USDT", "0", "100")

	store := NewStore(db, ownerProvider{1002: 10})
	err := store.ApplyPlan(context.Background(), settle.Plan{
		DealID: 9003,
		Symbol: "BTC-USDT",
		Mutations: []settle.BalanceMutation{
			{OrderID: 1002, Asset: "USDT", Type: settle.MutationReleaseFrozen, Amount: "200"},
		},
	})
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("ApplyPlan() error = %v, want ErrInsufficientBalance", err)
	}
}

func TestStoreRejectsNilDB(t *testing.T) {
	store := NewStore(nil, ownerProvider{})

	err := store.ApplyPlan(context.Background(), validPlan())
	if !errors.Is(err, model.ErrNilDB) {
		t.Fatalf("ApplyPlan() error = %v, want model.ErrNilDB", err)
	}
}

func openTestDB(t testing.TB) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	return db
}

func seedBalance(t testing.TB, db *gorm.DB, userID int64, asset string, available string, frozen string) {
	t.Helper()

	if err := db.Create(&model.Balance{
		UserID:    userID,
		Asset:     asset,
		Available: available,
		Frozen:    frozen,
		CreatedAt: time.Unix(1, 0),
		UpdatedAt: time.Unix(1, 0),
	}).Error; err != nil {
		t.Fatalf("seed balance error = %v", err)
	}
}

func assertBalance(t *testing.T, db *gorm.DB, userID int64, asset string, available string, frozen string) {
	t.Helper()

	var balance model.Balance
	if err := db.First(&balance, "user_id = ? AND asset = ?", userID, asset).Error; err != nil {
		t.Fatalf("balance First() error = %v", err)
	}
	if balance.Available != available || balance.Frozen != frozen {
		t.Fatalf("balance %d/%s = available %s frozen %s, want %s/%s", userID, asset, balance.Available, balance.Frozen, available, frozen)
	}
}

func assertLedgerCount(t *testing.T, db *gorm.DB, want int64) {
	t.Helper()
	var count int64
	if err := db.Model(&model.Ledger{}).Count(&count).Error; err != nil {
		t.Fatalf("ledger Count() error = %v", err)
	}
	if count != want {
		t.Fatalf("ledger count = %d, want %d", count, want)
	}
}

func assertSettlementLedger(t *testing.T, db *gorm.DB, businessKey string, typ model.LedgerType, availableBefore string, availableAfter string, frozenBefore string, frozenAfter string) {
	t.Helper()
	var ledger model.Ledger
	if err := db.First(&ledger, "business_key = ?", businessKey).Error; err != nil {
		t.Fatalf("ledger First() error = %v", err)
	}
	if ledger.Type != string(typ) ||
		ledger.AvailableBefore != availableBefore ||
		ledger.AvailableAfter != availableAfter ||
		ledger.FrozenBefore != frozenBefore ||
		ledger.FrozenAfter != frozenAfter {
		t.Fatalf("ledger = %+v", ledger)
	}
}

func validPlan() settle.Plan {
	return settle.Plan{
		DealID:      9001,
		Symbol:      "BTC-USDT",
		QuoteAmount: "200",
		Mutations: []settle.BalanceMutation{
			{OrderID: 1002, Asset: "USDT", Type: settle.MutationReleaseFrozen, Amount: "200"},
			{OrderID: 1002, Asset: "USDT", Type: settle.MutationDebitAvailable, Amount: "200"},
			{OrderID: 1002, Asset: "BTC", Type: settle.MutationCreditAvailable, Amount: "2"},
			{OrderID: 1001, Asset: "USDT", Type: settle.MutationCreditAvailable, Amount: "200"},
		},
	}
}
