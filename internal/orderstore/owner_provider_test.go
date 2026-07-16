package orderstore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/settlepersist"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestOwnerProviderUserIDForOrder(t *testing.T) {
	db := openTestDB(t)
	if err := db.Create(&model.Order{
		ID:           1001,
		UserID:       42,
		Symbol:       "BTC-USDT",
		Side:         "BUY",
		Price:        100,
		Quantity:     2,
		RemainingQty: 2,
		Status:       string(model.OrderStatusNew),
		CreatedAt:    time.Unix(1, 0),
		UpdatedAt:    time.Unix(1, 0),
	}).Error; err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	userID, err := NewOwnerProvider(db).UserIDForOrder(context.Background(), 1001)
	if err != nil {
		t.Fatalf("UserIDForOrder() error = %v", err)
	}
	if userID != 42 {
		t.Fatalf("userID = %d, want 42", userID)
	}
}

func TestOwnerProviderNotFound(t *testing.T) {
	_, err := NewOwnerProvider(openTestDB(t)).UserIDForOrder(context.Background(), 404)
	if !errors.Is(err, settlepersist.ErrOrderOwnerNotFound) {
		t.Fatalf("UserIDForOrder() error = %v, want ErrOrderOwnerNotFound", err)
	}
}

func TestOwnerProviderRejectsNilDB(t *testing.T) {
	_, err := NewOwnerProvider(nil).UserIDForOrder(context.Background(), 1001)
	if !errors.Is(err, model.ErrNilDB) {
		t.Fatalf("UserIDForOrder() error = %v, want model.ErrNilDB", err)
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
