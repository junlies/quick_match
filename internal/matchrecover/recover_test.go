package matchrecover

import (
	"context"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRecoverOpenOrders(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(100, 0)
	orders := []model.Order{
		{ID: 1001, Symbol: "BTC-USDT", Side: "SELL", Price: 100, Quantity: 5, RemainingQty: 2, Status: string(model.OrderStatusPartialFilled), CreatedAt: now.Add(time.Second), UpdatedAt: now},
		{ID: 1000, Symbol: "BTC-USDT", Side: "SELL", Price: 100, Quantity: 2, RemainingQty: 2, Status: string(model.OrderStatusNew), CreatedAt: now, UpdatedAt: now},
		{ID: 1002, Symbol: "BTC-USDT", Side: "SELL", Price: 100, Quantity: 9, RemainingQty: 0, Status: string(model.OrderStatusFilled), CreatedAt: now, UpdatedAt: now},
		{ID: 1003, Symbol: "ETH-USDT", Side: "SELL", Price: 100, Quantity: 9, RemainingQty: 9, Status: string(model.OrderStatusNew), CreatedAt: now, UpdatedAt: now},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	count, err := RecoverOpenOrders(context.Background(), db, engine, "BTC-USDT")
	if err != nil {
		t.Fatalf("RecoverOpenOrders() error = %v", err)
	}
	if count != 2 {
		t.Fatalf("recovered count = %d, want 2", count)
	}

	result, err := engine.Process(matchcore.Order{
		ID:       2000,
		Symbol:   "BTC-USDT",
		Side:     matchcore.SideBuy,
		Price:    100,
		Quantity: 4,
	})
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if len(result.Deals) != 2 {
		t.Fatalf("deals len = %d, want 2", len(result.Deals))
	}
	if result.Deals[0].MakerOrderID != 1000 || result.Deals[0].Quantity != 2 {
		t.Fatalf("first deal = %+v, want maker 1000 qty 2", result.Deals[0])
	}
	if result.Deals[1].MakerOrderID != 1001 || result.Deals[1].Quantity != 2 {
		t.Fatalf("second deal = %+v, want maker 1001 qty 2", result.Deals[1])
	}
}

func TestRecoverOpenOrdersPreservesSelfTradePreventionInputs(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(100, 0)
	order := model.Order{
		ID:                  1001,
		UserID:              42,
		AccountGroupID:      9001,
		Symbol:              "BTC-USDT",
		Side:                "SELL",
		SelfTradePrevention: string(matchcore.SelfTradePreventionCancelTaker),
		Price:               100,
		Quantity:            2,
		RemainingQty:        2,
		Status:              string(model.OrderStatusNew),
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	if _, err := RecoverOpenOrders(context.Background(), db, engine, "BTC-USDT"); err != nil {
		t.Fatalf("RecoverOpenOrders() error = %v", err)
	}

	result, err := engine.Process(matchcore.Order{
		ID:                  2000,
		UserID:              43,
		AccountGroupID:      9001,
		Symbol:              "BTC-USDT",
		Side:                matchcore.SideBuy,
		SelfTradePrevention: matchcore.SelfTradePreventionCancelTaker,
		Price:               100,
		Quantity:            2,
	})
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if result.Status != matchcore.OrderStatusCanceled || len(result.Deals) != 0 || len(result.STPResults) != 1 {
		t.Fatalf("result = %+v, want STP canceled taker without deals", result)
	}
}

func TestRecoverOpenOrdersRejectsNilDB(t *testing.T) {
	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{Symbol: "BTC-USDT", TickSize: 1, LotSize: 1})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	_, err = RecoverOpenOrders(context.Background(), nil, engine, "BTC-USDT")
	if err != model.ErrNilDB {
		t.Fatalf("RecoverOpenOrders() error = %v, want model.ErrNilDB", err)
	}
}

func TestRecoverLatestSequence(t *testing.T) {
	db := openTestDB(t)
	now := time.Unix(100, 0)
	if err := db.Create(&model.Deal{ID: 9001, Sequence: 10, Symbol: "BTC-USDT", TakerOrderID: 1002, MakerOrderID: 1001, Price: 100, Quantity: 2, QuoteAmount: "200", CreatedAt: now}).Error; err != nil {
		t.Fatalf("deal Create() error = %v", err)
	}
	if err := db.Create(&model.OrderStateEvent{EventID: "evt-1", EventType: "ORDER_STATE_CHANGED", Sequence: 12, Symbol: "BTC-USDT", OrderID: 1001, UserID: 42, Status: "CANCELED", Reason: "cancel_requested", Payload: "{}", CreatedAt: now}).Error; err != nil {
		t.Fatalf("order state Create() error = %v", err)
	}

	sequence, err := RecoverLatestSequence(context.Background(), db, "BTC-USDT")
	if err != nil {
		t.Fatalf("RecoverLatestSequence() error = %v", err)
	}
	if sequence != 12 {
		t.Fatalf("sequence = %d, want 12", sequence)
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
