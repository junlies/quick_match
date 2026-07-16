package checkpoint

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreSavesAndUpdatesCheckpoint(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time { return time.UnixMilli(1234) }))

	if err := store.Save(context.Background(), Record{Symbol: "BTC-USDT", Topic: "orders", Partition: 1, Offset: 10, Sequence: 5}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := store.Save(context.Background(), Record{Symbol: "BTC-USDT", Topic: "orders", Partition: 1, Offset: 11, Sequence: 6}); err != nil {
		t.Fatalf("second Save() error = %v", err)
	}
	record, err := store.Load(context.Background(), "BTC-USDT", "orders", 1)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if record.Offset != 11 || record.Sequence != 6 {
		t.Fatalf("record = %+v, want offset 11 sequence 6", record)
	}

	var count int64
	if err := db.Model(&model.Checkpoint{}).Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("checkpoint count = %d, want 1", count)
	}
}

func TestStoreRejectsInvalidCheckpoint(t *testing.T) {
	err := NewStore(openTestDB(t)).Save(context.Background(), Record{})
	if !errors.Is(err, ErrInvalidCheckpoint) {
		t.Fatalf("Save() error = %v, want ErrInvalidCheckpoint", err)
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
