package deadletter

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

func TestStoreRecordsDeadLetter(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time { return time.UnixMilli(1234) }))

	if err := store.Record(context.Background(), messaging.Message{Topic: "orders", Key: "k", Partition: 1, Offset: 2, Value: []byte(`{"bad":true}`)}, errors.New("bad message")); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	var saved model.DeadLetter
	if err := db.First(&saved, "topic = ?", "orders").Error; err != nil {
		t.Fatalf("DeadLetter First() error = %v", err)
	}
	if saved.Key != "k" || saved.Partition != 1 || saved.Offset != 2 || saved.Payload != `{"bad":true}` || saved.Error != "bad message" || !saved.CreatedAt.Equal(time.UnixMilli(1234)) {
		t.Fatalf("saved = %+v", saved)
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
