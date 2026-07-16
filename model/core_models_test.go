package model

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func parseSchema(t *testing.T, value any) *schema.Schema {
	t.Helper()

	parsed, err := schema.Parse(value, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("schema.Parse() error = %v", err)
	}

	return parsed
}

func requireFieldDBName(t *testing.T, parsed *schema.Schema, fieldName, dbName string) {
	t.Helper()

	field := parsed.FieldsByName[fieldName]
	if field == nil {
		t.Fatalf("field %s not found", fieldName)
	}
	if field.DBName != dbName {
		t.Fatalf("field %s DBName = %q, want %q", fieldName, field.DBName, dbName)
	}
}

func TestBalanceSchema(t *testing.T) {
	parsed := parseSchema(t, &Balance{})
	if parsed.Table != "balances" {
		t.Fatalf("table = %q, want balances", parsed.Table)
	}

	requireFieldDBName(t, parsed, "UserID", "user_id")
	requireFieldDBName(t, parsed, "Asset", "asset")
	requireFieldDBName(t, parsed, "Available", "available")
	requireFieldDBName(t, parsed, "Frozen", "frozen")

	for _, fieldName := range []string{"UserID", "Asset"} {
		field := parsed.FieldsByName[fieldName]
		if tag := field.TagSettings["UNIQUEINDEX"]; tag != "idx_balances_user_asset" {
			t.Fatalf("%s UNIQUEINDEX = %q, want idx_balances_user_asset", fieldName, tag)
		}
	}
}

func TestLedgerSchema(t *testing.T) {
	parsed := parseSchema(t, &Ledger{})
	if parsed.Table != "ledgers" {
		t.Fatalf("table = %q, want ledgers", parsed.Table)
	}

	fields := map[string]string{
		"BusinessKey":     "business_key",
		"UserID":          "user_id",
		"Asset":           "asset",
		"Type":            "type",
		"Amount":          "amount",
		"AvailableBefore": "available_before",
		"AvailableAfter":  "available_after",
		"FrozenBefore":    "frozen_before",
		"FrozenAfter":     "frozen_after",
		"ReferenceType":   "reference_type",
		"ReferenceID":     "reference_id",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
	if tag := parsed.FieldsByName["BusinessKey"].TagSettings["UNIQUEINDEX"]; tag != "idx_ledgers_business_key" {
		t.Fatalf("BusinessKey UNIQUEINDEX = %q, want idx_ledgers_business_key", tag)
	}
}

func TestFundFreezeSchema(t *testing.T) {
	parsed := parseSchema(t, &FundFreeze{})
	if parsed.Table != "fund_freezes" {
		t.Fatalf("table = %q, want fund_freezes", parsed.Table)
	}

	fields := map[string]string{
		"IdempotencyKey": "idempotency_key",
		"UserID":         "user_id",
		"OrderID":        "order_id",
		"Symbol":         "symbol",
		"Asset":          "asset",
		"Amount":         "amount",
		"Reason":         "reason",
		"Status":         "status",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
	if tag := parsed.FieldsByName["IdempotencyKey"].TagSettings["UNIQUEINDEX"]; tag != "idx_fund_freezes_idempotency_key" {
		t.Fatalf("IdempotencyKey UNIQUEINDEX = %q, want idx_fund_freezes_idempotency_key", tag)
	}
}

func TestRiskDecisionAuditSchema(t *testing.T) {
	parsed := parseSchema(t, &RiskDecisionAudit{})
	if parsed.Table != "risk_decision_audits" {
		t.Fatalf("table = %q, want risk_decision_audits", parsed.Table)
	}

	fields := map[string]string{
		"OrderID":        "order_id",
		"UserID":         "user_id",
		"AccountGroupID": "account_group_id",
		"Symbol":         "symbol",
		"Reason":         "reason",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestOrderSchema(t *testing.T) {
	parsed := parseSchema(t, &Order{})
	if parsed.Table != "orders" {
		t.Fatalf("table = %q, want orders", parsed.Table)
	}

	fields := map[string]string{
		"ID":                  "id",
		"UserID":              "user_id",
		"AccountGroupID":      "account_group_id",
		"Symbol":              "symbol",
		"Side":                "side",
		"TimeInForce":         "time_in_force",
		"PostOnly":            "post_only",
		"SelfTradePrevention": "self_trade_prevention",
		"Price":               "price",
		"Quantity":            "quantity",
		"RemainingQty":        "remaining_qty",
		"ExpiresAtMillis":     "expires_at_millis",
		"Status":              "status",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}

	for _, fieldName := range []string{"Symbol", "Status"} {
		field := parsed.FieldsByName[fieldName]
		if tag := field.TagSettings["INDEX"]; !strings.Contains(tag, "idx_orders_symbol_status") {
			t.Fatalf("%s INDEX = %q, want idx_orders_symbol_status", fieldName, tag)
		}
	}
}

func TestDealSchema(t *testing.T) {
	parsed := parseSchema(t, &Deal{})
	if parsed.Table != "deals" {
		t.Fatalf("table = %q, want deals", parsed.Table)
	}

	fields := map[string]string{
		"ID":           "id",
		"Sequence":     "sequence",
		"Symbol":       "symbol",
		"TakerOrderID": "taker_order_id",
		"MakerOrderID": "maker_order_id",
		"TakerRole":    "taker_role",
		"MakerRole":    "maker_role",
		"Price":        "price",
		"Quantity":     "quantity",
		"QuoteAmount":  "quote_amount",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}

	if !parsed.FieldsByName["ID"].PrimaryKey {
		t.Fatal("Deal.ID must be primary key for idempotent writes")
	}
}

func TestFeeScheduleSchema(t *testing.T) {
	parsed := parseSchema(t, &FeeSchedule{})
	if parsed.Table != "fee_schedules" {
		t.Fatalf("table = %q, want fee_schedules", parsed.Table)
	}

	fields := map[string]string{
		"Symbol":         "symbol",
		"UserTier":       "user_tier",
		"Role":           "role",
		"FeeAssetMode":   "fee_asset_mode",
		"FeeAsset":       "fee_asset",
		"RateBps":        "rate_bps",
		"MinFee":         "min_fee",
		"FeePrecision":   "fee_precision",
		"RebateBps":      "rebate_bps",
		"StartsAtMillis": "starts_at_millis",
		"EndsAtMillis":   "ends_at_millis",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestFeeRecordSchema(t *testing.T) {
	parsed := parseSchema(t, &FeeRecord{})
	if parsed.Table != "fee_records" {
		t.Fatalf("table = %q, want fee_records", parsed.Table)
	}

	fields := map[string]string{
		"DealID":       "deal_id",
		"OrderID":      "order_id",
		"UserID":       "user_id",
		"Symbol":       "symbol",
		"Role":         "role",
		"UserTier":     "user_tier",
		"Asset":        "asset",
		"Amount":       "amount",
		"RebateAmount": "rebate_amount",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestOrderBookSnapshotSchema(t *testing.T) {
	parsed := parseSchema(t, &OrderBookSnapshot{})
	if parsed.Table != "order_book_snapshots" {
		t.Fatalf("table = %q, want order_book_snapshots", parsed.Table)
	}
	fields := map[string]string{
		"Symbol":   "symbol",
		"Sequence": "sequence",
		"Checksum": "checksum",
		"Payload":  "payload",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestCheckpointSchema(t *testing.T) {
	parsed := parseSchema(t, &Checkpoint{})
	if parsed.Table != "checkpoints" {
		t.Fatalf("table = %q, want checkpoints", parsed.Table)
	}
	fields := map[string]string{
		"Symbol":    "symbol",
		"Topic":     "topic",
		"Partition": "partition",
		"Offset":    "offset",
		"Sequence":  "sequence",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestDeadLetterSchema(t *testing.T) {
	parsed := parseSchema(t, &DeadLetter{})
	if parsed.Table != "dead_letters" {
		t.Fatalf("table = %q, want dead_letters", parsed.Table)
	}
	fields := map[string]string{
		"Topic":     "topic",
		"Partition": "partition",
		"Offset":    "offset",
		"Key":       "key",
		"Payload":   "payload",
		"Error":     "error",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestSymbolAssignmentSchema(t *testing.T) {
	parsed := parseSchema(t, &SymbolAssignment{})
	if parsed.Table != "symbol_assignments" {
		t.Fatalf("table = %q, want symbol_assignments", parsed.Table)
	}
	fields := map[string]string{
		"Symbol":        "symbol",
		"OwnerInstance": "owner_instance",
		"LeaseUntil":    "lease_until",
		"Version":       "version",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestAuditLogSchema(t *testing.T) {
	parsed := parseSchema(t, &AuditLog{})
	if parsed.Table != "audit_logs" {
		t.Fatalf("table = %q, want audit_logs", parsed.Table)
	}
	fields := map[string]string{
		"TraceID":        "trace_id",
		"ActorID":        "actor_id",
		"Action":         "action",
		"Symbol":         "symbol",
		"OrderID":        "order_id",
		"DealID":         "deal_id",
		"UserID":         "user_id",
		"RequestSummary": "request_summary",
		"Result":         "result",
		"Reason":         "reason",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestClientRequestSchema(t *testing.T) {
	parsed := parseSchema(t, &ClientRequest{})
	if parsed.Table != "client_requests" {
		t.Fatalf("table = %q, want client_requests", parsed.Table)
	}
	fields := map[string]string{
		"UserID":          "user_id",
		"Action":          "action",
		"ClientRequestID": "client_request_id",
		"OrderID":         "order_id",
		"Symbol":          "symbol",
		"Payload":         "payload",
	}
	for fieldName, dbName := range fields {
		requireFieldDBName(t, parsed, fieldName, dbName)
	}
}

func TestCoreModelsDoNotUseSoftDelete(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeOf(Balance{}), reflect.TypeOf(Ledger{}), reflect.TypeOf(Order{}), reflect.TypeOf(Deal{})} {
		if _, ok := typ.FieldByName("DeletedAt"); ok {
			t.Fatalf("%s must not include DeletedAt", typ.Name())
		}
	}
}

func TestOrderStatusTransitions(t *testing.T) {
	valid := [][2]OrderStatus{
		{OrderStatusNew, OrderStatusPartialFilled},
		{OrderStatusNew, OrderStatusFilled},
		{OrderStatusNew, OrderStatusCanceled},
		{OrderStatusNew, OrderStatusRejected},
		{OrderStatusNew, OrderStatusExpired},
		{OrderStatusPartialFilled, OrderStatusFilled},
		{OrderStatusPartialFilled, OrderStatusCanceled},
		{OrderStatusPartialFilled, OrderStatusExpired},
	}
	for _, transition := range valid {
		if !CanTransitionOrderStatus(transition[0], transition[1]) {
			t.Fatalf("transition %s -> %s should be valid", transition[0], transition[1])
		}
	}

	invalid := [][2]OrderStatus{
		{OrderStatusFilled, OrderStatusNew},
		{OrderStatusCanceled, OrderStatusFilled},
		{OrderStatusRejected, OrderStatusNew},
		{OrderStatusPartialFilled, OrderStatusRejected},
	}
	for _, transition := range invalid {
		if CanTransitionOrderStatus(transition[0], transition[1]) {
			t.Fatalf("transition %s -> %s should be invalid", transition[0], transition[1])
		}
	}
}

func TestOpenOrderStatuses(t *testing.T) {
	statuses := OpenOrderStatuses()
	if len(statuses) != 2 || statuses[0] != OrderStatusNew || statuses[1] != OrderStatusPartialFilled {
		t.Fatalf("OpenOrderStatuses() = %v, want NEW and PARTIAL_FILLED", statuses)
	}
}

func TestScopeOpenOrders(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DryRun: true})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}

	tx := db.Scopes(ScopeOpenOrders("BTC-USDT")).Find(&[]Order{})
	sql := tx.Statement.SQL.String()
	vars := tx.Statement.Vars

	if !strings.Contains(sql, "symbol = ?") {
		t.Fatalf("SQL = %q, want symbol predicate", sql)
	}
	if !strings.Contains(sql, "status IN") {
		t.Fatalf("SQL = %q, want status IN predicate", sql)
	}
	if len(vars) != 3 || vars[0] != "BTC-USDT" || vars[1] != string(OrderStatusNew) || vars[2] != string(OrderStatusPartialFilled) {
		t.Fatalf("vars = %#v, want symbol and open statuses", vars)
	}
}
