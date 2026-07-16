package orderrisk

import (
	"context"
	"testing"

	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreRecordsRiskDecision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	store := NewStore(db)

	if err := store.RecordRiskDecision(context.Background(), order.RiskAuditEvent{
		OrderID:         1001,
		UserID:          42,
		AccountGroupID:  9001,
		Symbol:          "BTC-USDT",
		Reason:          order.RiskReasonAccountFrozen,
		CreatedAtMillis: 123456789,
	}); err != nil {
		t.Fatalf("RecordRiskDecision() error = %v", err)
	}

	var record model.RiskDecisionAudit
	if err := db.First(&record, "order_id = ?", 1001).Error; err != nil {
		t.Fatalf("RiskDecisionAudit First() error = %v", err)
	}
	if record.UserID != 42 || record.AccountGroupID != 9001 || record.Symbol != "BTC-USDT" || record.Reason != order.RiskReasonAccountFrozen {
		t.Fatalf("record = %+v", record)
	}
}
