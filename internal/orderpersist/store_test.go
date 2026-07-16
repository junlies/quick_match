package orderpersist

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStorePersistsSubmittedOrder(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time {
		return time.UnixMilli(2000)
	}))

	err := store.PersistSubmittedOrder(context.Background(), validEvent())
	if err != nil {
		t.Fatalf("PersistSubmittedOrder() error = %v", err)
	}

	var saved model.Order
	if err := db.First(&saved, "id = ?", 1001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.ID != 1001 ||
		saved.UserID != 42 ||
		saved.AccountGroupID != 9001 ||
		saved.Symbol != "BTC-USDT" ||
		saved.Side != "BUY" ||
		saved.TimeInForce != "GTC" ||
		saved.PostOnly ||
		saved.SelfTradePrevention != "CANCEL_TAKER" ||
		saved.Price != 6312345 ||
		saved.Quantity != 123450 ||
		saved.RemainingQty != 123450 ||
		saved.Status != string(model.OrderStatusNew) ||
		!saved.CreatedAt.Equal(time.UnixMilli(1234)) ||
		!saved.UpdatedAt.Equal(time.UnixMilli(2000)) {
		t.Fatalf("saved order = %+v", saved)
	}
}

func TestStorePersistSubmittedOrderIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)

	if err := store.PersistSubmittedOrder(context.Background(), validEvent()); err != nil {
		t.Fatalf("first PersistSubmittedOrder() error = %v", err)
	}
	duplicate := validEvent()
	duplicate.Price = 1
	duplicate.Quantity = 1
	if err := store.PersistSubmittedOrder(context.Background(), duplicate); err != nil {
		t.Fatalf("duplicate PersistSubmittedOrder() error = %v", err)
	}

	var count int64
	if err := db.Model(&model.Order{}).Where("id = ?", 1001).Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("order count = %d, want 1", count)
	}

	var saved model.Order
	if err := db.First(&saved, "id = ?", 1001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Price != 6312345 || saved.Quantity != 123450 {
		t.Fatalf("duplicate changed saved order = %+v", saved)
	}
}

func TestStoreRejectsInvalidEvent(t *testing.T) {
	store := NewStore(openTestDB(t))
	event := validEvent()
	event.OrderID = 0

	err := store.PersistSubmittedOrder(context.Background(), event)
	if !errors.Is(err, ErrInvalidOrderEvent) {
		t.Fatalf("PersistSubmittedOrder() error = %v, want ErrInvalidOrderEvent", err)
	}
}

func TestStoreRejectsNilDB(t *testing.T) {
	store := NewStore(nil)

	err := store.PersistSubmittedOrder(context.Background(), validEvent())
	if !errors.Is(err, model.ErrNilDB) {
		t.Fatalf("PersistSubmittedOrder() error = %v, want model.ErrNilDB", err)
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

func validEvent() messaging.OrderSubmitted {
	return messaging.OrderSubmitted{
		EventID:             "order:1001",
		EventType:           messaging.EventOrderSubmitted,
		OrderID:             1001,
		UserID:              42,
		AccountGroupID:      9001,
		Symbol:              "BTC-USDT",
		Side:                "BUY",
		TimeInForce:         "GTC",
		PostOnly:            false,
		SelfTradePrevention: "CANCEL_TAKER",
		Price:               6312345,
		Quantity:            123450,
		CreatedAtMillis:     1234,
	}
}
