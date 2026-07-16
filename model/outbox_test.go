package model

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMatchResultOutboxSchema(t *testing.T) {
	parsed := parseSchema(t, &MatchResultOutbox{})
	if parsed.Table != "match_result_outboxes" {
		t.Fatalf("table = %q, want match_result_outboxes", parsed.Table)
	}

	fields := map[string]string{
		"DealID":      "deal_id",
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

	if tag := parsed.FieldsByName["DealID"].TagSettings["UNIQUEINDEX"]; tag != "idx_match_result_outboxes_deal_id" {
		t.Fatalf("DealID UNIQUEINDEX = %q, want idx_match_result_outboxes_deal_id", tag)
	}
}

func TestMatchResultOutboxDoesNotUseSoftDelete(t *testing.T) {
	if _, ok := reflect.TypeOf(MatchResultOutbox{}).FieldByName("DeletedAt"); ok {
		t.Fatal("MatchResultOutbox must not include DeletedAt")
	}
}

func TestOutboxStatusTransitions(t *testing.T) {
	valid := [][2]OutboxStatus{
		{OutboxStatusPending, OutboxStatusProcessing},
		{OutboxStatusProcessing, OutboxStatusSucceeded},
		{OutboxStatusProcessing, OutboxStatusFailed},
		{OutboxStatusFailed, OutboxStatusProcessing},
	}
	for _, transition := range valid {
		if !CanTransitionOutboxStatus(transition[0], transition[1]) {
			t.Fatalf("transition %s -> %s should be valid", transition[0], transition[1])
		}
	}

	invalid := [][2]OutboxStatus{
		{OutboxStatusSucceeded, OutboxStatusPending},
		{OutboxStatusSucceeded, OutboxStatusFailed},
		{OutboxStatusPending, OutboxStatusSucceeded},
	}
	for _, transition := range invalid {
		if CanTransitionOutboxStatus(transition[0], transition[1]) {
			t.Fatalf("transition %s -> %s should be invalid", transition[0], transition[1])
		}
	}
}

func TestScopeRetryableOutbox(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}

	now := time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)
	tx := db.Scopes(ScopeRetryableOutbox(now, 5)).Find(&[]MatchResultOutbox{})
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
		t.Fatalf("vars = %#v", vars)
	}
}
