package orderfunds

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreFreezesFunds(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "1000", "200")
	store := NewStore(db, WithClock(func() time.Time { return time.UnixMilli(1234) }))

	if err := store.Freeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("Freeze() error = %v", err)
	}
	assertBalance(t, db, 42, "USDT", "700", "500")
	assertLedger(t, db, "order:1001:freeze:ledger:freeze", model.LedgerTypeFreeze, "1000", "700", "200", "500")

	var record model.FundFreeze
	if err := db.First(&record, "idempotency_key = ?", "order:1001:freeze").Error; err != nil {
		t.Fatalf("FundFreeze First() error = %v", err)
	}
	if record.UserID != 42 ||
		record.OrderID != 1001 ||
		record.Amount != "300" ||
		record.Reason != "ORDER_FREEZE" ||
		record.Status != string(model.FundFreezeStatusFrozen) ||
		!record.CreatedAt.Equal(time.UnixMilli(1234)) ||
		!record.UpdatedAt.Equal(time.UnixMilli(1234)) {
		t.Fatalf("record = %+v", record)
	}
}

func TestStoreFreezeIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "1000", "200")
	store := NewStore(db)

	if err := store.Freeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("first Freeze() error = %v", err)
	}
	if err := store.Freeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("duplicate Freeze() error = %v", err)
	}
	assertBalance(t, db, 42, "USDT", "700", "500")
}

func TestStoreFreezeRejectsInsufficientFunds(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "100", "0")
	store := NewStore(db)

	err := store.Freeze(context.Background(), validFreeze())
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("Freeze() error = %v, want ErrInsufficientFunds", err)
	}
	assertBalance(t, db, 42, "USDT", "100", "0")
}

func TestStoreReleaseFreezeRestoresBalanceAndMarksRecord(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "1000", "200")
	store := NewStore(db)
	if err := store.Freeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("Freeze() error = %v", err)
	}

	releaseClock := time.UnixMilli(5678)
	store = NewStore(db, WithClock(func() time.Time { return releaseClock }))
	if err := store.ReleaseFreeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("ReleaseFreeze() error = %v", err)
	}
	assertBalance(t, db, 42, "USDT", "1000", "200")
	assertLedger(t, db, "order:1001:freeze:ledger:release", model.LedgerTypeRelease, "700", "1000", "500", "200")

	var record model.FundFreeze
	if err := db.First(&record, "idempotency_key = ?", "order:1001:freeze").Error; err != nil {
		t.Fatalf("FundFreeze First() error = %v", err)
	}
	if record.Status != string(model.FundFreezeStatusReleased) || !record.UpdatedAt.Equal(releaseClock) {
		t.Fatalf("record = %+v", record)
	}
}

func TestStoreReleaseFreezeIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "1000", "200")
	store := NewStore(db)
	if err := store.Freeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("Freeze() error = %v", err)
	}
	if err := store.ReleaseFreeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("first ReleaseFreeze() error = %v", err)
	}
	if err := store.ReleaseFreeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("duplicate ReleaseFreeze() error = %v", err)
	}
	assertBalance(t, db, 42, "USDT", "1000", "200")
	var count int64
	if err := db.Model(&model.Ledger{}).Where("business_key LIKE ?", "order:1001:freeze:ledger:release").Count(&count).Error; err != nil {
		t.Fatalf("ledger Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("release ledger count = %d, want 1", count)
	}
}

func TestStoreReleaseOrderUsesFrozenRecord(t *testing.T) {
	db := openTestDB(t)
	seedBalance(t, db, 42, "USDT", "1000", "200")
	store := NewStore(db)
	if err := store.Freeze(context.Background(), validFreeze()); err != nil {
		t.Fatalf("Freeze() error = %v", err)
	}

	if err := store.ReleaseOrder(context.Background(), 1001, "cancel_requested"); err != nil {
		t.Fatalf("ReleaseOrder() error = %v", err)
	}

	assertBalance(t, db, 42, "USDT", "1000", "200")
	assertLedger(t, db, "order:1001:freeze:ledger:cancel_requested", model.LedgerTypeRelease, "700", "1000", "500", "200")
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

func assertBalance(t *testing.T, db *gorm.DB, userID int64, asset string, available string, frozen string) {
	t.Helper()
	var balance model.Balance
	if err := db.First(&balance, "user_id = ? AND asset = ?", userID, asset).Error; err != nil {
		t.Fatalf("balance First() error = %v", err)
	}
	if balance.Available != available || balance.Frozen != frozen {
		t.Fatalf("balance = %s/%s, want %s/%s", balance.Available, balance.Frozen, available, frozen)
	}
}

func assertLedger(t *testing.T, db *gorm.DB, businessKey string, typ model.LedgerType, availableBefore string, availableAfter string, frozenBefore string, frozenAfter string) {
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

func validFreeze() order.FreezeRequest {
	return order.FreezeRequest{
		UserID:         42,
		OrderID:        1001,
		Symbol:         "BTC-USDT",
		Asset:          "USDT",
		Amount:         "300",
		IdempotencyKey: "order:1001:freeze",
	}
}
