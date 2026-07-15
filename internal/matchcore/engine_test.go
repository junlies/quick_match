package matchcore

import (
	"errors"
	"testing"
)

func testSpec() SymbolSpec {
	return SymbolSpec{
		Symbol:     "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 100,
		QtyScale:   100000000,
		TickSize:   1,
		LotSize:    1,
	}
}

func mustEngine(t *testing.T) *Engine {
	t.Helper()

	engine, err := NewEngine(testSpec())
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	return engine
}

func mustProcess(t *testing.T, engine *Engine, order Order) ProcessResult {
	t.Helper()

	result, err := engine.Process(order)
	if err != nil {
		t.Fatalf("Process(%+v) error = %v", order, err)
	}

	return result
}

func TestBuyOrderMatchesExistingSellAtMakerPrice(t *testing.T) {
	engine := mustEngine(t)

	sell := Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 5}
	sellResult := mustProcess(t, engine, sell)
	if sellResult.Status != OrderStatusNew || sellResult.RemainingQty != 5 || len(sellResult.Deals) != 0 {
		t.Fatalf("sell result = %+v, want NEW with full remainder and no deals", sellResult)
	}

	buy := Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 110, Quantity: 5}
	result := mustProcess(t, engine, buy)

	if result.Status != OrderStatusFilled {
		t.Fatalf("status = %s, want %s", result.Status, OrderStatusFilled)
	}
	if result.RemainingQty != 0 {
		t.Fatalf("remaining = %d, want 0", result.RemainingQty)
	}
	if len(result.Deals) != 1 {
		t.Fatalf("deals len = %d, want 1", len(result.Deals))
	}

	deal := result.Deals[0]
	if deal.TakerOrderID != 101 || deal.MakerOrderID != 100 || deal.Symbol != "BTC-USDT" || deal.Price != 100 || deal.Quantity != 5 {
		t.Fatalf("deal = %+v, want taker 101 maker 100 price 100 qty 5", deal)
	}
}

func TestSellOrderMatchesExistingBuyAtMakerPrice(t *testing.T) {
	engine := mustEngine(t)

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideBuy, Price: 110, Quantity: 4})
	result := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 4})

	if result.Status != OrderStatusFilled {
		t.Fatalf("status = %s, want %s", result.Status, OrderStatusFilled)
	}
	if len(result.Deals) != 1 {
		t.Fatalf("deals len = %d, want 1", len(result.Deals))
	}

	deal := result.Deals[0]
	if deal.TakerOrderID != 101 || deal.MakerOrderID != 100 || deal.Price != 110 || deal.Quantity != 4 {
		t.Fatalf("deal = %+v, want taker 101 maker 100 price 110 qty 4", deal)
	}
}

func TestPartialFillLeavesIncomingRemainderOnBook(t *testing.T) {
	engine := mustEngine(t)

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 3})
	result := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 5})

	if result.Status != OrderStatusPartialFilled {
		t.Fatalf("status = %s, want %s", result.Status, OrderStatusPartialFilled)
	}
	if result.RemainingQty != 2 {
		t.Fatalf("remaining = %d, want 2", result.RemainingQty)
	}
	if len(result.Deals) != 1 || result.Deals[0].Quantity != 3 {
		t.Fatalf("deals = %+v, want one deal with qty 3", result.Deals)
	}

	takeRemainder := mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})
	if takeRemainder.Status != OrderStatusFilled {
		t.Fatalf("status = %s, want %s", takeRemainder.Status, OrderStatusFilled)
	}
	if len(takeRemainder.Deals) != 1 || takeRemainder.Deals[0].MakerOrderID != 101 || takeRemainder.Deals[0].Quantity != 2 {
		t.Fatalf("deals = %+v, want maker 101 qty 2", takeRemainder.Deals)
	}
}

func TestBestPricePriorityAcrossLevels(t *testing.T) {
	engine := mustEngine(t)

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 105, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideSell, Price: 103, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Price: 105, Quantity: 3})
	gotPrices := []int64{result.Deals[0].Price, result.Deals[1].Price, result.Deals[2].Price}
	wantPrices := []int64{100, 103, 105}

	for i := range wantPrices {
		if gotPrices[i] != wantPrices[i] {
			t.Fatalf("deal prices = %v, want %v", gotPrices, wantPrices)
		}
	}
}

func TestSamePriceFIFOByAscendingOrderID(t *testing.T) {
	engine := mustEngine(t)

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	gotMakers := []int64{result.Deals[0].MakerOrderID, result.Deals[1].MakerOrderID}
	wantMakers := []int64{100, 101}

	for i := range wantMakers {
		if gotMakers[i] != wantMakers[i] {
			t.Fatalf("maker order IDs = %v, want %v", gotMakers, wantMakers)
		}
	}
}

func TestOutOfOrderInsertMaintainsFIFOByOrderID(t *testing.T) {
	engine := mustEngine(t)

	mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 3})
	gotMakers := []int64{result.Deals[0].MakerOrderID, result.Deals[1].MakerOrderID, result.Deals[2].MakerOrderID}
	wantMakers := []int64{100, 101, 102}

	for i := range wantMakers {
		if gotMakers[i] != wantMakers[i] {
			t.Fatalf("maker order IDs = %v, want %v", gotMakers, wantMakers)
		}
	}
}

func TestInvalidOrderDoesNotMutateBook(t *testing.T) {
	engine := mustEngine(t)

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	_, err := engine.Process(Order{ID: 101, Symbol: "ETH-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if !errors.Is(err, ErrSymbolMismatch) {
		t.Fatalf("error = %v, want ErrSymbolMismatch", err)
	}

	result := mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if result.Status != OrderStatusFilled {
		t.Fatalf("status = %s, want %s", result.Status, OrderStatusFilled)
	}
	if len(result.Deals) != 1 || result.Deals[0].MakerOrderID != 100 || result.Deals[0].Quantity != 2 {
		t.Fatalf("deals = %+v, want original maker 100 untouched", result.Deals)
	}
}
