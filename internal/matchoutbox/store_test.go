package matchoutbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestStoreEnqueuesMatchResult(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time {
		return time.UnixMilli(2000)
	}))

	err := store.EnqueueMatchResult(context.Background(), validResult())
	if err != nil {
		t.Fatalf("EnqueueMatchResult() error = %v", err)
	}

	var saved model.MatchResultOutbox
	if err := db.First(&saved, "deal_id = ?", 9001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.DealID != 9001 ||
		saved.Sequence != 7 ||
		saved.Symbol != "BTC-USDT" ||
		saved.Status != string(model.OutboxStatusPending) ||
		saved.Attempts != 0 ||
		!saved.CreatedAt.Equal(time.UnixMilli(2000)) ||
		!saved.UpdatedAt.Equal(time.UnixMilli(2000)) {
		t.Fatalf("saved outbox = %+v", saved)
	}

	var payload messaging.MatchResult
	if err := json.Unmarshal([]byte(saved.Payload), &payload); err != nil {
		t.Fatalf("payload Unmarshal() error = %v", err)
	}
	if payload.DealID != 9001 || payload.Sequence != 7 || payload.Symbol != "BTC-USDT" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestStoreEnqueueMatchResultIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)

	if err := store.EnqueueMatchResult(context.Background(), validResult()); err != nil {
		t.Fatalf("first EnqueueMatchResult() error = %v", err)
	}
	duplicate := validResult()
	duplicate.Symbol = "ETH-USDT"
	if err := store.EnqueueMatchResult(context.Background(), duplicate); err != nil {
		t.Fatalf("duplicate EnqueueMatchResult() error = %v", err)
	}

	var count int64
	if err := db.Model(&model.MatchResultOutbox{}).Where("deal_id = ?", 9001).Count(&count).Error; err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("outbox count = %d, want 1", count)
	}

	var saved model.MatchResultOutbox
	if err := db.First(&saved, "deal_id = ?", 9001).Error; err != nil {
		t.Fatalf("First() error = %v", err)
	}
	if saved.Symbol != "BTC-USDT" {
		t.Fatalf("duplicate changed saved outbox = %+v", saved)
	}
}

func TestStoreEnqueuesOrderStateEvent(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db, WithClock(func() time.Time {
		return time.UnixMilli(2000)
	}))

	err := store.EnqueueOrderStateEvent(context.Background(), validOrderStateEvent())
	if err != nil {
		t.Fatalf("EnqueueOrderStateEvent() error = %v", err)
	}

	var saved model.OrderStateEvent
	if err := db.First(&saved, "event_id = ?", "order_state:stp:1002:1001:taker").Error; err != nil {
		t.Fatalf("First() order state event error = %v", err)
	}
	if saved.OrderID != 1002 ||
		saved.Sequence != 8 ||
		saved.UserID != 42 ||
		saved.AccountGroupID != 9001 ||
		saved.CounterOrderID != 1001 ||
		saved.Status != "CANCELED" ||
		saved.Reason != "self_trade_prevention" ||
		!saved.CreatedAt.Equal(time.UnixMilli(2000)) {
		t.Fatalf("saved event = %+v", saved)
	}

	var outbox model.OrderEventOutbox
	if err := db.First(&outbox, "event_id = ?", "order_state:stp:1002:1001:taker").Error; err != nil {
		t.Fatalf("First() order event outbox error = %v", err)
	}
	if outbox.Sequence != 8 ||
		outbox.Symbol != "BTC-USDT" ||
		outbox.Status != string(model.OutboxStatusPending) ||
		outbox.Attempts != 0 ||
		!outbox.CreatedAt.Equal(time.UnixMilli(2000)) ||
		!outbox.UpdatedAt.Equal(time.UnixMilli(2000)) {
		t.Fatalf("saved outbox = %+v", outbox)
	}
}

func TestStoreEnqueueOrderStateEventIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)

	if err := store.EnqueueOrderStateEvent(context.Background(), validOrderStateEvent()); err != nil {
		t.Fatalf("first EnqueueOrderStateEvent() error = %v", err)
	}
	duplicate := validOrderStateEvent()
	duplicate.Symbol = "ETH-USDT"
	if err := store.EnqueueOrderStateEvent(context.Background(), duplicate); err != nil {
		t.Fatalf("duplicate EnqueueOrderStateEvent() error = %v", err)
	}

	var count int64
	if err := db.Model(&model.OrderStateEvent{}).Where("event_id = ?", duplicate.EventID).Count(&count).Error; err != nil {
		t.Fatalf("Count() event error = %v", err)
	}
	if count != 1 {
		t.Fatalf("order state event count = %d, want 1", count)
	}
	if err := db.Model(&model.OrderEventOutbox{}).Where("event_id = ?", duplicate.EventID).Count(&count).Error; err != nil {
		t.Fatalf("Count() outbox error = %v", err)
	}
	if count != 1 {
		t.Fatalf("order event outbox count = %d, want 1", count)
	}
}

func TestStoreRejectsInvalidMatchResult(t *testing.T) {
	store := NewStore(openTestDB(t))
	result := validResult()
	result.DealID = 0

	err := store.EnqueueMatchResult(context.Background(), result)
	if !errors.Is(err, ErrInvalidMatchResult) {
		t.Fatalf("EnqueueMatchResult() error = %v, want ErrInvalidMatchResult", err)
	}
}

func TestStoreRejectsInvalidOrderStateEvent(t *testing.T) {
	store := NewStore(openTestDB(t))
	event := validOrderStateEvent()
	event.OrderID = 0

	err := store.EnqueueOrderStateEvent(context.Background(), event)
	if !errors.Is(err, ErrInvalidOrderEvent) {
		t.Fatalf("EnqueueOrderStateEvent() error = %v, want ErrInvalidOrderEvent", err)
	}
}

func TestStoreRejectsNilDB(t *testing.T) {
	store := NewStore(nil)

	err := store.EnqueueMatchResult(context.Background(), validResult())
	if !errors.Is(err, model.ErrNilDB) {
		t.Fatalf("EnqueueMatchResult() error = %v, want model.ErrNilDB", err)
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

func validResult() messaging.MatchResult {
	return messaging.MatchResult{
		EventID:      "deal:9001",
		EventType:    messaging.EventMatchResult,
		Sequence:     7,
		DealID:       9001,
		Symbol:       "BTC-USDT",
		TakerOrderID: 1002,
		MakerOrderID: 1001,
		Price:        100,
		Quantity:     2,
		QuoteAmount:  "200",
	}
}

func validOrderStateEvent() messaging.OrderStateEvent {
	return messaging.OrderStateEvent{
		EventID:             "order_state:stp:1002:1001:taker",
		EventType:           messaging.EventOrderStateChanged,
		Sequence:            8,
		Symbol:              "BTC-USDT",
		OrderID:             1002,
		UserID:              42,
		AccountGroupID:      9001,
		CounterOrderID:      1001,
		Status:              "CANCELED",
		Reason:              "self_trade_prevention",
		SelfTradePrevention: "CANCEL_TAKER",
	}
}
