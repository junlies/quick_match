package model

import (
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestOrderStateEventSchema(t *testing.T) {
	parsed := parseSchema(t, &OrderStateEvent{})
	if parsed.Table != "order_state_events" {
		t.Fatalf("table = %q, want order_state_events", parsed.Table)
	}

	fields := map[string]string{
		"EventID":             "event_id",
		"EventType":           "event_type",
		"Sequence":            "sequence",
		"Symbol":              "symbol",
		"OrderID":             "order_id",
		"UserID":              "user_id",
		"AccountGroupID":      "account_group_id",
		"CounterOrderID":      "counter_order_id",
		"Status":              "status",
		"Reason":              "reason",
		"SelfTradePrevention": "self_trade_prevention",
		"Payload":             "payload",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestOrderEventOutboxSchema(t *testing.T) {
	parsed := parseSchema(t, &OrderEventOutbox{})
	if parsed.Table != "order_event_outboxes" {
		t.Fatalf("table = %q, want order_event_outboxes", parsed.Table)
	}

	fields := map[string]string{
		"EventID":     "event_id",
		"Sequence":    "sequence",
		"Symbol":      "symbol",
		"Payload":     "payload",
		"Status":      "status",
		"Attempts":    "attempts",
		"NextRetryAt": "next_retry_at",
		"LastError":   "last_error",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestScopeRetryableOrderEventOutbox(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}

	now := time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)
	tx := db.Scopes(ScopeRetryableOrderEventOutbox(now, 5)).Find(&[]OrderEventOutbox{})
	sql := tx.Statement.SQL.String()
	vars := tx.Statement.Vars

	for _, want := range []string{"status IN", "attempts < ?", "next_retry_at"} {
		if !strings.Contains(sql, want) {
			t.Fatalf("SQL = %q, want %q", sql, want)
		}
	}
	if len(vars) != 4 ||
		vars[0] != string(OutboxStatusPending) ||
		vars[1] != string(OutboxStatusFailed) ||
		vars[2] != 5 ||
		vars[3] != now {
		t.Fatalf("vars = %#v, want retry scope vars", vars)
	}
}
