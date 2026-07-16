package model

import (
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAutoMigrateRejectsNilDB(t *testing.T) {
	err := AutoMigrate(nil)
	if !errors.Is(err, ErrNilDB) {
		t.Fatalf("AutoMigrate(nil) error = %v, want ErrNilDB", err)
	}
}

func TestAutoMigrateCreatesCoreTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}

	if err := AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}

	for _, table := range []string{"symbols", "balances", "fund_freezes", "orders", "deals", "order_state_events", "match_result_outboxes", "order_event_outboxes"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("table %s was not migrated", table)
		}
	}
}
