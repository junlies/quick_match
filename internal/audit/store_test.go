package audit

import (
	"context"
	"testing"
	"time"

	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreRecordsAuditLog(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	store := NewStore(db, WithClock(func() time.Time { return time.UnixMilli(1234) }))

	if err := store.Record(context.Background(), Event{TraceID: "trace-1", ActorID: "user:42", Action: "submit_order", Symbol: "BTC-USDT", OrderID: 1001, UserID: 42, RequestSummary: "side=BUY", Result: "REJECTED", Reason: "risk"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	var saved model.AuditLog
	if err := db.First(&saved, "trace_id = ?", "trace-1").Error; err != nil {
		t.Fatalf("AuditLog First() error = %v", err)
	}
	if saved.ActorID != "user:42" || saved.Action != "submit_order" || saved.OrderID != 1001 || saved.Reason != "risk" || !saved.CreatedAt.Equal(time.UnixMilli(1234)) {
		t.Fatalf("saved = %+v", saved)
	}
}
