package matchpersist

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

func TestStorePersistsMatchResult(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time {
		return time.UnixMilli(2000)
	}))

	err := store.PersistMatchResult(context.Background(), validResult())
	if err != nil {
		t.Fatalf("PersistMatchResult() error = %v", err)
	}

	var saved model.Deal
	if err := db.First(&saved, "id = ?", 9001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.ID != 9001 ||
		saved.Sequence != 7 ||
		saved.Symbol != "BTC-USDT" ||
		saved.TakerOrderID != 1002 ||
		saved.MakerOrderID != 1001 ||
		saved.TakerRole != "TAKER" ||
		saved.MakerRole != "MAKER" ||
		saved.Price != 100 ||
		saved.Quantity != 2 ||
		saved.QuoteAmount != "200" ||
		!saved.CreatedAt.Equal(time.UnixMilli(1234)) {
		t.Fatalf("saved deal = %+v", saved)
	}
}

func TestStorePersistMatchResultIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)

	if err := store.PersistMatchResult(context.Background(), validResult()); err != nil {
		t.Fatalf("first PersistMatchResult() error = %v", err)
	}
	duplicate := validResult()
	duplicate.Price = 1
	duplicate.Quantity = 1
	if err := store.PersistMatchResult(context.Background(), duplicate); err != nil {
		t.Fatalf("duplicate PersistMatchResult() error = %v", err)
	}

	var count int64
	if err := db.Model(&model.Deal{}).Where("id = ?", 9001).Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("deal count = %d, want 1", count)
	}

	var saved model.Deal
	if err := db.First(&saved, "id = ?", 9001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Price != 100 || saved.Quantity != 2 {
		t.Fatalf("duplicate changed saved deal = %+v", saved)
	}
}

func TestStoreRejectsInvalidMatchResult(t *testing.T) {
	store := NewStore(openTestDB(t))
	result := validResult()
	result.DealID = 0

	err := store.PersistMatchResult(context.Background(), result)
	if !errors.Is(err, ErrInvalidMatchResult) {
		t.Fatalf("PersistMatchResult() error = %v, want ErrInvalidMatchResult", err)
	}
}

func TestStoreRejectsNilDB(t *testing.T) {
	store := NewStore(nil)

	err := store.PersistMatchResult(context.Background(), validResult())
	if !errors.Is(err, model.ErrNilDB) {
		t.Fatalf("PersistMatchResult() error = %v, want model.ErrNilDB", err)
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

func validResult() messaging.MatchResult {
	return messaging.MatchResult{
		EventID:            "deal:9001",
		EventType:          messaging.EventMatchResult,
		Sequence:           7,
		DealID:             9001,
		Symbol:             "BTC-USDT",
		TakerOrderID:       1002,
		MakerOrderID:       1001,
		TakerLiquidityRole: "TAKER",
		MakerLiquidityRole: "MAKER",
		Price:              100,
		Quantity:           2,
		QuoteAmount:        "200",
		CreatedAtMillis:    1234,
	}
}
