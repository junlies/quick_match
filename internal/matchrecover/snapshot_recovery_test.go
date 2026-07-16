package matchrecover

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/model"
	"gorm.io/gorm"
)

type fakeSnapshotLoader struct {
	state matchcore.SnapshotState
	err   error
}

type fakeIncrementProvider struct {
	events []IncrementEvent
}

func (l fakeSnapshotLoader) LoadLatest(context.Context, string) (matchcore.SnapshotState, error) {
	if l.err != nil {
		return matchcore.SnapshotState{}, l.err
	}
	return l.state, nil
}

func (p fakeIncrementProvider) EventsAfter(context.Context, string, int64) ([]IncrementEvent, error) {
	return p.events, nil
}

func TestRecoverWithSnapshotReplaysIncrementsAndComparesOpenOrders(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(1, 0)
	if err := db.Create(&model.Order{ID: 1001, Symbol: "BTC-USDT", Side: "SELL", TimeInForce: "GTC", Price: 100, Quantity: 2, RemainingQty: 2, Status: string(model.OrderStatusNew), CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("order Create() error = %v", err)
	}
	state := matchcore.SnapshotState{Symbol: "BTC-USDT", Sequence: 5}
	engine, err := RecoverWithSnapshot(context.Background(), db, matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1}, fakeSnapshotLoader{state: state}, fakeIncrementProvider{events: []IncrementEvent{
		{Sequence: 6, Order: matchcore.Order{ID: 1001, Symbol: "BTC-USDT", Side: matchcore.SideSell, Price: 100, Quantity: 2}},
	}})
	if err != nil {
		t.Fatalf("RecoverWithSnapshot() error = %v", err)
	}
	if engine.Sequence() != 6 {
		t.Fatalf("sequence = %d, want 6", engine.Sequence())
	}
}

func TestRecoverWithSnapshotFallsBackWhenSnapshotMissing(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(1, 0)
	if err := db.Create(&model.Order{ID: 1001, Symbol: "BTC-USDT", Side: "SELL", TimeInForce: "GTC", Price: 100, Quantity: 2, RemainingQty: 2, Status: string(model.OrderStatusNew), CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("order Create() error = %v", err)
	}
	engine, err := RecoverWithSnapshot(context.Background(), db, matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1}, fakeSnapshotLoader{err: gorm.ErrRecordNotFound}, nil)
	if err != nil {
		t.Fatalf("RecoverWithSnapshot() error = %v", err)
	}
	if _, err := engine.OrderPosition("BTC-USDT", 1001); err != nil {
		t.Fatalf("OrderPosition() error = %v", err)
	}
}

func TestRecoverWithSnapshotRejectsDamagedSnapshot(t *testing.T) {
	snapshotErr := errors.New("checksum mismatch")
	_, err := RecoverWithSnapshot(context.Background(), nil, matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1}, fakeSnapshotLoader{err: snapshotErr}, nil)
	if !errors.Is(err, snapshotErr) {
		t.Fatalf("RecoverWithSnapshot() error = %v, want snapshot error", err)
	}
}

func TestRecoverWithSnapshotDetectsIncrementGap(t *testing.T) {
	_, err := RecoverWithSnapshot(context.Background(), nil, matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1}, fakeSnapshotLoader{state: matchcore.SnapshotState{Symbol: "BTC-USDT", Sequence: 5}}, fakeIncrementProvider{events: []IncrementEvent{
		{Sequence: 7, Order: matchcore.Order{ID: 1001, Symbol: "BTC-USDT", Side: matchcore.SideSell, Price: 100, Quantity: 2}},
	}})
	if !errors.Is(err, ErrIncrementMissing) {
		t.Fatalf("RecoverWithSnapshot() error = %v, want ErrIncrementMissing", err)
	}
}

func TestRecoverWithSnapshotSkipsDuplicateIncrement(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(1, 0)
	if err := db.Create(&model.Order{ID: 1001, Symbol: "BTC-USDT", Side: "SELL", TimeInForce: "GTC", Price: 100, Quantity: 2, RemainingQty: 2, Status: string(model.OrderStatusNew), CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("order Create() error = %v", err)
	}
	engine, err := RecoverWithSnapshot(context.Background(), db, matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1}, fakeSnapshotLoader{state: matchcore.SnapshotState{Symbol: "BTC-USDT", Sequence: 5}}, fakeIncrementProvider{events: []IncrementEvent{
		{Sequence: 5, Order: matchcore.Order{ID: 9999, Symbol: "BTC-USDT", Side: matchcore.SideSell, Price: 99, Quantity: 1}},
		{Sequence: 6, Order: matchcore.Order{ID: 1001, Symbol: "BTC-USDT", Side: matchcore.SideSell, Price: 100, Quantity: 2}},
	}})
	if err != nil {
		t.Fatalf("RecoverWithSnapshot() error = %v", err)
	}
	if _, err := engine.OrderPosition("BTC-USDT", 9999); err == nil {
		t.Fatal("duplicate/old increment order 9999 restored, want skipped")
	}
}

func TestCompareOpenOrdersDetectsMismatch(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(1, 0)
	if err := db.Create(&model.Order{ID: 1001, Symbol: "BTC-USDT", Side: "SELL", TimeInForce: "GTC", Price: 100, Quantity: 2, RemainingQty: 2, Status: string(model.OrderStatusNew), CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("order Create() error = %v", err)
	}
	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	err = CompareOpenOrders(context.Background(), db, engine, "BTC-USDT")
	if !errors.Is(err, ErrRecoveryInconsistent) {
		t.Fatalf("CompareOpenOrders() error = %v, want ErrRecoveryInconsistent", err)
	}
}
