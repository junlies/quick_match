package leader

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreAcquireRenewAndStealExpiredLease(t *testing.T) {
	now := time.Unix(100, 0)
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time { return now }))

	assignment, err := store.Acquire(context.Background(), "BTC-USDT", "match-a", time.Minute)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if assignment.OwnerInstance != "match-a" || assignment.Version != 1 {
		t.Fatalf("assignment = %+v", assignment)
	}

	if _, err := store.Acquire(context.Background(), "BTC-USDT", "match-b", time.Minute); !errors.Is(err, ErrLeaseHeld) {
		t.Fatalf("Acquire held lease error = %v, want ErrLeaseHeld", err)
	}

	renewed, err := store.Renew(context.Background(), "BTC-USDT", "match-a", 2*time.Minute)
	if err != nil {
		t.Fatalf("Renew() error = %v", err)
	}
	if renewed.Version != 2 || !renewed.LeaseUntil.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("renewed = %+v", renewed)
	}

	now = now.Add(3 * time.Minute)
	stolen, err := store.Acquire(context.Background(), "BTC-USDT", "match-b", time.Minute)
	if err != nil {
		t.Fatalf("Acquire expired lease error = %v", err)
	}
	if stolen.OwnerInstance != "match-b" || stolen.Version != 3 {
		t.Fatalf("stolen = %+v", stolen)
	}
}

func TestStoreRenewRejectsLostLease(t *testing.T) {
	now := time.Unix(100, 0)
	store := NewStore(openTestDB(t), WithClock(func() time.Time { return now }))
	if _, err := store.Acquire(context.Background(), "BTC-USDT", "match-a", time.Minute); err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if _, err := store.Renew(context.Background(), "BTC-USDT", "match-b", time.Minute); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("Renew() error = %v, want ErrLeaseLost", err)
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
