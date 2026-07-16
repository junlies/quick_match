package matchsnapshot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreSavesAndLoadsLatestSnapshot(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time { return time.UnixMilli(1234) }))
	state := matchcore.SnapshotState{
		Symbol:   "BTC-USDT",
		Sequence: 7,
		Asks: []matchcore.SnapshotLevel{{
			Price:  100,
			Orders: []matchcore.SnapshotOrder{{ID: 1001, Symbol: "BTC-USDT", Side: matchcore.SideSell, Price: 100, Quantity: 2, RemainingQty: 2}},
		}},
	}

	if err := store.Save(context.Background(), state); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	loaded, err := store.LoadLatest(context.Background(), "BTC-USDT")
	if err != nil {
		t.Fatalf("LoadLatest() error = %v", err)
	}
	if loaded.Symbol != state.Symbol || loaded.Sequence != state.Sequence || len(loaded.Asks) != 1 || loaded.Asks[0].Orders[0].ID != 1001 {
		t.Fatalf("loaded = %+v, want %+v", loaded, state)
	}

	var saved model.OrderBookSnapshot
	if err := db.First(&saved, "symbol = ?", "BTC-USDT").Error; err != nil {
		t.Fatalf("snapshot First() error = %v", err)
	}
	if saved.Checksum == "" || !saved.CreatedAt.Equal(time.UnixMilli(1234)) {
		t.Fatalf("saved snapshot = %+v", saved)
	}
}

func TestStoreRejectsChecksumMismatch(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	if err := store.Save(context.Background(), matchcore.SnapshotState{Symbol: "BTC-USDT", Sequence: 1}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := db.Model(&model.OrderBookSnapshot{}).Where("symbol = ?", "BTC-USDT").Update("payload", "{}").Error; err != nil {
		t.Fatalf("payload update error = %v", err)
	}

	_, err := store.LoadLatest(context.Background(), "BTC-USDT")
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("LoadLatest() error = %v, want ErrChecksumMismatch", err)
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
