package reconcile

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestReconcileUserAssetDetectsBalanceLedgerMismatch(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "90", "10")
	db.Create(&model.Ledger{
		BusinessKey:     "k1",
		UserID:          42,
		Asset:           "USDT",
		Type:            string(model.LedgerTypeFreeze),
		Amount:          "10",
		AvailableBefore: "100",
		AvailableAfter:  "80",
		FrozenBefore:    "0",
		FrozenAfter:     "20",
		ReferenceType:   "ORDER",
		ReferenceID:     "1001",
		CreatedAt:       time.Unix(1, 0),
	})

	report, err := New(db).ReconcileUserAsset(context.Background(), 42, "USDT")
	if err != nil {
		t.Fatalf("ReconcileUserAsset() error = %v", err)
	}
	if len(report.Discrepancies) != 2 {
		t.Fatalf("discrepancies = %+v, want 2", report.Discrepancies)
	}
	if !strings.Contains(report.Table(), "available_mismatch") || !strings.Contains(report.Table(), "frozen_mismatch") {
		t.Fatalf("table = %s", report.Table())
	}
}

func TestReconcileSymbolSettlementsDetectsMissingSettlementAndOrphanSettlement(t *testing.T) {
	db := openTestDB(t)
	db.Create(&model.Deal{ID: 9001, Symbol: "BTC-USDT", TakerOrderID: 1002, MakerOrderID: 1001, TakerRole: "TAKER", MakerRole: "MAKER", Price: 100, Quantity: 2, QuoteAmount: "200", CreatedAt: time.Unix(1, 0)})
	db.Create(&model.ProcessedSettlement{DealID: 9002, Symbol: "BTC-USDT", CreatedAt: time.Unix(1, 0)})

	report, err := New(db).ReconcileSymbolSettlements(context.Background(), "BTC-USDT")
	if err != nil {
		t.Fatalf("ReconcileSymbolSettlements() error = %v", err)
	}
	if len(report.Discrepancies) != 2 {
		t.Fatalf("discrepancies = %+v, want 2", report.Discrepancies)
	}
	if !strings.Contains(report.Table(), "deal_not_settled") || !strings.Contains(report.Table(), "settlement_without_deal") {
		t.Fatalf("table = %s", report.Table())
	}
}

func TestReconcileFrozenOpenOrdersDetectsFreezeMismatch(t *testing.T) {
	db := openTestDB(t)
	seedSymbol(t, db)
	seedBalance(t, db, 42, "USDT", "0", "199")
	db.Create(&model.Order{
		ID:           1001,
		UserID:       42,
		Symbol:       "BTC-USDT",
		Side:         "BUY",
		TimeInForce:  "GTC",
		Price:        100,
		Quantity:     2,
		RemainingQty: 2,
		Status:       string(model.OrderStatusNew),
		CreatedAt:    time.Unix(1, 0),
		UpdatedAt:    time.Unix(1, 0),
	})
	db.Create(&model.FundFreeze{
		IdempotencyKey: "order:1001:freeze",
		UserID:         42,
		OrderID:        1001,
		Symbol:         "BTC-USDT",
		Asset:          "USDT",
		Amount:         "100",
		Reason:         "ORDER_FREEZE",
		Status:         string(model.FundFreezeStatusFrozen),
		CreatedAt:      time.Unix(1, 0),
		UpdatedAt:      time.Unix(1, 0),
	})

	report, err := New(db).ReconcileFrozenOpenOrders(context.Background(), "BTC-USDT")
	if err != nil {
		t.Fatalf("ReconcileFrozenOpenOrders() error = %v", err)
	}
	if len(report.Discrepancies) != 2 {
		t.Fatalf("discrepancies = %+v, want 2", report.Discrepancies)
	}
	if !strings.Contains(report.Table(), "freeze_mismatch") || !strings.Contains(report.Table(), "frozen_balance_mismatch") {
		t.Fatalf("table = %s", report.Table())
	}
}

func TestReconcileFrozenOpenOrdersPassesWhenConsistent(t *testing.T) {
	db := openTestDB(t)
	seedSymbol(t, db)
	seedBalance(t, db, 42, "BTC", "0", "2")
	db.Create(&model.Order{
		ID:           1001,
		UserID:       42,
		Symbol:       "BTC-USDT",
		Side:         "SELL",
		TimeInForce:  "GTC",
		Price:        100,
		Quantity:     2,
		RemainingQty: 2,
		Status:       string(model.OrderStatusPartialFilled),
		CreatedAt:    time.Unix(1, 0),
		UpdatedAt:    time.Unix(1, 0),
	})
	db.Create(&model.FundFreeze{
		IdempotencyKey: "order:1001:freeze",
		UserID:         42,
		OrderID:        1001,
		Symbol:         "BTC-USDT",
		Asset:          "BTC",
		Amount:         "2",
		Reason:         "ORDER_FREEZE",
		Status:         string(model.FundFreezeStatusFrozen),
		CreatedAt:      time.Unix(1, 0),
		UpdatedAt:      time.Unix(1, 0),
	})

	report, err := New(db).ReconcileFrozenOpenOrders(context.Background(), "BTC-USDT")
	if err != nil {
		t.Fatalf("ReconcileFrozenOpenOrders() error = %v", err)
	}
	if !report.OK() {
		t.Fatalf("report = %+v, want ok", report)
	}
}

func openTestDB(t *testing.T) *gorm.DB {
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

func seedBalance(t *testing.T, db *gorm.DB, userID int64, asset string, available string, frozen string) {
	t.Helper()
	if err := db.Create(&model.Balance{UserID: userID, Asset: asset, Available: available, Frozen: frozen, CreatedAt: time.Unix(1, 0), UpdatedAt: time.Unix(1, 0)}).Error; err != nil {
		t.Fatalf("balance Create() error = %v", err)
	}
}

func seedSymbol(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Create(&model.Symbol{Code: "BTC-USDT", BaseAsset: "BTC", QuoteAsset: "USDT", PriceScale: 2, QtyScale: 8, TickSize: 1, LotSize: 1, Status: "TRADING", CreatedAt: time.Unix(1, 0), UpdatedAt: time.Unix(1, 0)}).Error; err != nil {
		t.Fatalf("symbol Create() error = %v", err)
	}
}
