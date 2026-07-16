package orderidempotency

import (
	"context"
	"testing"

	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreSavesAndLooksUpSubmit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	store := NewStore(db)
	normalized := order.NormalizedOrder{ID: 1001, UserID: 42, ClientRequestID: "req-1", Symbol: "BTC-USDT"}
	if err := store.SaveSubmit(context.Background(), 42, "req-1", normalized); err != nil {
		t.Fatalf("SaveSubmit() error = %v", err)
	}
	got, ok, err := store.LookupSubmit(context.Background(), 42, "req-1")
	if err != nil {
		t.Fatalf("LookupSubmit() error = %v", err)
	}
	if !ok || got.ID != 1001 || got.ClientRequestID != "req-1" {
		t.Fatalf("got=%+v ok=%v", got, ok)
	}
}
