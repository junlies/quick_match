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

func mustEngineAt(t *testing.T, nowMillis int64) *Engine {
	t.Helper()

	engine, err := NewEngine(testSpec(), WithClockMillis(func() int64 {
		return nowMillis
	}))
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

func TestEngineAssignsMonotonicSequences(t *testing.T) {
	engine := mustEngine(t)

	first := mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 5})
	second := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	cancel, err := engine.Cancel("BTC-USDT", 100)
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}

	if first.Sequence != 1 || second.Sequence != 2 || len(second.Deals) != 1 || second.Deals[0].Sequence != 3 || cancel.Sequence != 4 || engine.Sequence() != 4 {
		t.Fatalf("sequences first=%d second=%d deal=%v cancel=%d engine=%d", first.Sequence, second.Sequence, second.Deals, cancel.Sequence, engine.Sequence())
	}
}

func TestEngineRestoresInitialSequence(t *testing.T) {
	engine, err := NewEngine(testSpec(), WithInitialSequence(10))
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	result := mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	if result.Sequence != 11 {
		t.Fatalf("sequence = %d, want 11", result.Sequence)
	}
	engine.SetSequence(20)
	result = mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 101, Quantity: 1})
	if result.Sequence != 21 {
		t.Fatalf("sequence after SetSequence = %d, want 21", result.Sequence)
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

func TestMarketBuyConsumesBestAsksAndDoesNotRest(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Type: OrderTypeLimit, Price: 105, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Type: OrderTypeLimit, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideSell, Type: OrderTypeLimit, Price: 103, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Type: OrderTypeMarket, Quantity: 2})
	if result.Status != OrderStatusFilled || result.RemainingQty != 0 {
		t.Fatalf("result = %+v, want FILLED with no remaining", result)
	}
	if len(result.Deals) != 2 {
		t.Fatalf("deals len = %d, want 2", len(result.Deals))
	}
	if result.Deals[0].MakerOrderID != 101 || result.Deals[0].Price != 100 {
		t.Fatalf("first deal = %+v, want best ask maker 101 at 100", result.Deals[0])
	}
	if result.Deals[1].MakerOrderID != 102 || result.Deals[1].Price != 103 {
		t.Fatalf("second deal = %+v, want next ask maker 102 at 103", result.Deals[1])
	}
}

func TestMarketOrderExpiresWhenBookIsEmpty(t *testing.T) {
	engine := mustEngine(t)

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Type: OrderTypeMarket, Quantity: 2})
	if result.Status != OrderStatusExpired || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want EXPIRED with full remaining", result)
	}
}

func TestPartialMarketOrderDoesNotRest(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Type: OrderTypeMarket, Quantity: 2})
	if result.Status != OrderStatusPartialFilled || result.RemainingQty != 1 {
		t.Fatalf("result = %+v, want PARTIAL_FILLED with 1 remaining", result)
	}

	takeRemainder := mustProcess(t, engine, Order{ID: 201, Symbol: "BTC-USDT", Side: SideSell, Price: 1, Quantity: 1})
	if len(takeRemainder.Deals) != 0 {
		t.Fatalf("market remaining rested in book, deals = %+v", takeRemainder.Deals)
	}
}

func TestIOCPartialFillDoesNotRestRemainder(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, TimeInForce: TimeInForceIOC, Price: 100, Quantity: 2})
	if result.Status != OrderStatusPartialFilled || result.RemainingQty != 1 {
		t.Fatalf("result = %+v, want PARTIAL_FILLED with one remaining", result)
	}

	takeRemainder := mustProcess(t, engine, Order{ID: 201, Symbol: "BTC-USDT", Side: SideSell, Price: 1, Quantity: 1})
	if len(takeRemainder.Deals) != 0 {
		t.Fatalf("IOC remaining rested in book, deals = %+v", takeRemainder.Deals)
	}
}

func TestIOCExpiresWhenNothingMatches(t *testing.T) {
	engine := mustEngine(t)

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, TimeInForce: TimeInForceIOC, Price: 100, Quantity: 2})
	if result.Status != OrderStatusExpired || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want EXPIRED with full remaining", result)
	}
}

func TestFOKDoesNotMutateBookWhenFullQuantityUnavailable(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, TimeInForce: TimeInForceFOK, Price: 100, Quantity: 2})
	if result.Status != OrderStatusExpired || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want EXPIRED with full remaining and no deals", result)
	}

	taker := mustProcess(t, engine, Order{ID: 201, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 1})
	if len(taker.Deals) != 1 || taker.Deals[0].MakerOrderID != 100 {
		t.Fatalf("book mutated by failed FOK, taker = %+v", taker)
	}
}

func TestFOKFillsWhenFullQuantityAvailable(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, TimeInForce: TimeInForceFOK, Price: 100, Quantity: 2})
	if result.Status != OrderStatusFilled || result.RemainingQty != 0 || len(result.Deals) != 2 {
		t.Fatalf("result = %+v, want FILLED with two deals", result)
	}
}

func TestGTDExpiredOrderDoesNotMutateBook(t *testing.T) {
	engine := mustEngineAt(t, 2000)

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, TimeInForce: TimeInForceGTD, ExpiresAtMillis: 1999, Price: 100, Quantity: 2})
	if result.Status != OrderStatusExpired || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want EXPIRED with full remaining", result)
	}

	taker := mustProcess(t, engine, Order{ID: 201, Symbol: "BTC-USDT", Side: SideSell, Price: 1, Quantity: 2})
	if len(taker.Deals) != 0 {
		t.Fatalf("expired GTD order rested in book, taker = %+v", taker)
	}
}

func TestGTDRequiresExpiration(t *testing.T) {
	engine := mustEngine(t)

	_, err := engine.Process(Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, TimeInForce: TimeInForceGTD, Price: 100, Quantity: 2})
	if !errors.Is(err, ErrInvalidOrder) {
		t.Fatalf("Process() error = %v, want ErrInvalidOrder", err)
	}
}

func TestPostOnlyLimitOrderRestsWhenItWouldNotMatch(t *testing.T) {
	engine := mustEngine(t)

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, PostOnly: true, Price: 99, Quantity: 2})
	if result.Status != OrderStatusNew || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want NEW resting post-only order", result)
	}

	taker := mustProcess(t, engine, Order{ID: 201, Symbol: "BTC-USDT", Side: SideSell, Price: 99, Quantity: 2})
	if len(taker.Deals) != 1 || taker.Deals[0].MakerOrderID != 200 {
		t.Fatalf("post-only order did not rest as maker, taker = %+v", taker)
	}
}

func TestPostOnlyLimitOrderExpiresWhenItWouldMatch(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	result := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, PostOnly: true, Price: 100, Quantity: 2})
	if result.Status != OrderStatusExpired || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want EXPIRED post-only order with no deals", result)
	}
	if result.RejectReason != RejectReasonPostOnlyWouldTake {
		t.Fatalf("reject reason = %q, want %q", result.RejectReason, RejectReasonPostOnlyWouldTake)
	}

	taker := mustProcess(t, engine, Order{ID: 201, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if len(taker.Deals) != 1 || taker.Deals[0].MakerOrderID != 100 {
		t.Fatalf("post-only attempt mutated maker book, taker = %+v", taker)
	}
}

func TestPostOnlyMarketOrderIsInvalid(t *testing.T) {
	engine := mustEngine(t)

	_, err := engine.Process(Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Type: OrderTypeMarket, PostOnly: true, Quantity: 2})
	if !errors.Is(err, ErrInvalidOrder) {
		t.Fatalf("Process() error = %v, want ErrInvalidOrder", err)
	}
}

func TestNonTradingSymbolStatusRejectsOrder(t *testing.T) {
	spec := testSpec()
	spec.Status = SymbolStatusHalted
	engine, err := NewEngine(spec)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	result := mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if result.Status != OrderStatusRejected || result.RejectReason != RejectReasonSymbolNotTrading {
		t.Fatalf("result = %+v, want symbol not trading rejection", result)
	}
}

func TestAuctionStatusRestsLimitOrdersWithoutMatching(t *testing.T) {
	spec := testSpec()
	spec.Status = SymbolStatusAuctionOpen
	engine, err := NewEngine(spec)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})
	result := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if result.Status != OrderStatusNew || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want resting auction order without deals", result)
	}
}

func TestSTPCancelTakerPreventsSelfTradeAndLeavesMaker(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 42, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelTaker, Price: 100, Quantity: 2})
	if result.Status != OrderStatusCanceled || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want CANCELED with full remaining and no deals", result)
	}
	if len(result.STPResults) != 1 ||
		result.STPResults[0].MakerOrderID != 100 ||
		result.STPResults[0].TakerOrderID != 200 ||
		!result.STPResults[0].CanceledTaker ||
		result.STPResults[0].CanceledMaker {
		t.Fatalf("STP results = %+v, want cancel taker against maker 100", result.STPResults)
	}

	otherUser := mustProcess(t, engine, Order{ID: 201, UserID: 7, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if len(otherUser.Deals) != 1 || otherUser.Deals[0].MakerOrderID != 100 {
		t.Fatalf("maker was removed by cancel_taker STP, otherUser = %+v", otherUser)
	}
}

func TestSTPCancelMakerRemovesSelfMakerAndContinuesMatching(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, UserID: 7, Symbol: "BTC-USDT", Side: SideSell, Price: 101, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 42, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelMaker, Price: 101, Quantity: 1})
	if result.Status != OrderStatusFilled || result.RemainingQty != 0 {
		t.Fatalf("result = %+v, want FILLED after skipping self maker", result)
	}
	if len(result.STPResults) != 1 ||
		result.STPResults[0].MakerOrderID != 100 ||
		result.STPResults[0].TakerOrderID != 200 ||
		result.STPResults[0].CanceledTaker ||
		!result.STPResults[0].CanceledMaker {
		t.Fatalf("STP results = %+v, want cancel maker 100", result.STPResults)
	}
	if len(result.Deals) != 1 || result.Deals[0].MakerOrderID != 101 {
		t.Fatalf("deals = %+v, want trade with non-self maker 101", result.Deals)
	}

	removedMaker := mustProcess(t, engine, Order{ID: 201, UserID: 7, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 1})
	if len(removedMaker.Deals) != 0 {
		t.Fatalf("self maker was not removed, removedMaker = %+v", removedMaker)
	}
}

func TestSTPCancelMakerRemovesMultipleSelfMakersAndContinuesMatching(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 102, UserID: 7, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 42, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelMaker, Price: 100, Quantity: 1})
	if result.Status != OrderStatusFilled || result.RemainingQty != 0 {
		t.Fatalf("result = %+v, want FILLED after removing self makers", result)
	}
	if len(result.STPResults) != 2 ||
		result.STPResults[0].MakerOrderID != 100 ||
		result.STPResults[1].MakerOrderID != 101 {
		t.Fatalf("STP results = %+v, want makers 100 and 101 canceled", result.STPResults)
	}
	if len(result.Deals) != 1 || result.Deals[0].MakerOrderID != 102 {
		t.Fatalf("deals = %+v, want trade with non-self maker 102", result.Deals)
	}
}

func TestSTPCancelBothRemovesMakerAndCancelsTaker(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 42, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelBoth, Price: 100, Quantity: 2})
	if result.Status != OrderStatusCanceled || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want CANCELED with full remaining and no deals", result)
	}
	if len(result.STPResults) != 1 ||
		!result.STPResults[0].CanceledTaker ||
		!result.STPResults[0].CanceledMaker {
		t.Fatalf("STP results = %+v, want cancel both", result.STPResults)
	}

	otherUser := mustProcess(t, engine, Order{ID: 201, UserID: 7, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if len(otherUser.Deals) != 0 {
		t.Fatalf("maker was not removed by cancel_both STP, otherUser = %+v", otherUser)
	}
}

func TestSTPDifferentUsersStillMatch(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 7, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelTaker, Price: 100, Quantity: 2})
	if result.Status != OrderStatusFilled || len(result.Deals) != 1 || len(result.STPResults) != 0 {
		t.Fatalf("result = %+v, want normal fill without STP", result)
	}
}

func TestSTPSameAccountGroupPreventsSelfTrade(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 42, AccountGroupID: 9001, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 43, AccountGroupID: 9001, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelTaker, Price: 100, Quantity: 2})
	if result.Status != OrderStatusCanceled || result.RemainingQty != 2 || len(result.Deals) != 0 {
		t.Fatalf("result = %+v, want CANCELED with no deals for same account group", result)
	}
	if len(result.STPResults) != 1 || result.STPResults[0].MakerOrderID != 100 {
		t.Fatalf("STP results = %+v, want maker 100", result.STPResults)
	}
}

func TestSTPAfterPartialFillCancelsTakerRemainder(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, UserID: 7, Symbol: "BTC-USDT", Side: SideSell, Price: 99, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, UserID: 42, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})

	result := mustProcess(t, engine, Order{ID: 200, UserID: 42, Symbol: "BTC-USDT", Side: SideBuy, SelfTradePrevention: SelfTradePreventionCancelTaker, Price: 100, Quantity: 2})
	if result.Status != OrderStatusCanceled || result.RemainingQty != 1 {
		t.Fatalf("result = %+v, want CANCELED with one remaining", result)
	}
	if len(result.Deals) != 1 || result.Deals[0].MakerOrderID != 100 {
		t.Fatalf("deals = %+v, want first fill against non-self maker", result.Deals)
	}
	if len(result.STPResults) != 1 || result.STPResults[0].MakerOrderID != 101 {
		t.Fatalf("STP results = %+v, want STP against maker 101", result.STPResults)
	}
}

func TestCancelRestingOrder(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	result, err := engine.Cancel("BTC-USDT", 100)
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if result.OrderID != 100 || result.Status != OrderStatusCanceled || result.RemainingQty != 2 {
		t.Fatalf("cancel result = %+v", result)
	}

	taker := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if len(taker.Deals) != 0 {
		t.Fatalf("canceled order matched, deals = %+v", taker.Deals)
	}
}

func TestCancelUnknownOrder(t *testing.T) {
	engine := mustEngine(t)

	_, err := engine.Cancel("BTC-USDT", 404)
	if !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("Cancel() error = %v, want ErrOrderNotFound", err)
	}
}

func TestCancelPartialFilledRemainder(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 1})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 3})

	result, err := engine.Cancel("BTC-USDT", 101)
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if result.RemainingQty != 2 || result.Status != OrderStatusCanceled {
		t.Fatalf("cancel result = %+v, want canceled remaining 2", result)
	}

	taker := mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})
	if len(taker.Deals) != 0 {
		t.Fatalf("canceled remainder matched, deals = %+v", taker.Deals)
	}
}

func TestAmendRestingOrderPrice(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 105, Quantity: 2})

	result, err := engine.Amend("BTC-USDT", 100, 100, 2)
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if result.OrderID != 100 || result.Status != OrderStatusNew || result.RemainingQty != 2 {
		t.Fatalf("amend result = %+v", result)
	}

	taker := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 2})
	if len(taker.Deals) != 1 || taker.Deals[0].MakerOrderID != 100 || taker.Deals[0].Price != 100 {
		t.Fatalf("deals = %+v, want amended maker at 100", taker.Deals)
	}
}

func TestAmendRestingOrderQuantity(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 5})

	result, err := engine.Amend("BTC-USDT", 100, 100, 3)
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if result.RemainingQty != 3 {
		t.Fatalf("amend result = %+v, want remaining 3", result)
	}

	taker := mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 5})
	if taker.RemainingQty != 2 || len(taker.Deals) != 1 || taker.Deals[0].Quantity != 3 {
		t.Fatalf("taker = %+v, want only amended quantity 3 matched", taker)
	}
}

func TestAmendQuantityDecreaseKeepsPriority(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 5})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 5})

	if _, err := engine.Amend("BTC-USDT", 100, 100, 3); err != nil {
		t.Fatalf("Amend() error = %v", err)
	}

	taker := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 8})
	gotMakers := []int64{taker.Deals[0].MakerOrderID, taker.Deals[1].MakerOrderID}
	wantMakers := []int64{100, 101}
	for i := range wantMakers {
		if gotMakers[i] != wantMakers[i] {
			t.Fatalf("makers = %v, want %v", gotMakers, wantMakers)
		}
	}
}

func TestAmendQuantityIncreaseLosesPriority(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 3})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 3})

	if _, err := engine.Amend("BTC-USDT", 100, 100, 4); err != nil {
		t.Fatalf("Amend() error = %v", err)
	}

	taker := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 7})
	gotMakers := []int64{taker.Deals[0].MakerOrderID, taker.Deals[1].MakerOrderID}
	wantMakers := []int64{101, 100}
	for i := range wantMakers {
		if gotMakers[i] != wantMakers[i] {
			t.Fatalf("makers = %v, want %v", gotMakers, wantMakers)
		}
	}
}

func TestAmendPriceChangeLosesPriority(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 101, Quantity: 2})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	if _, err := engine.Amend("BTC-USDT", 100, 100, 2); err != nil {
		t.Fatalf("Amend() error = %v", err)
	}

	taker := mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 4})
	gotMakers := []int64{taker.Deals[0].MakerOrderID, taker.Deals[1].MakerOrderID}
	wantMakers := []int64{101, 100}
	for i := range wantMakers {
		if gotMakers[i] != wantMakers[i] {
			t.Fatalf("makers = %v, want %v", gotMakers, wantMakers)
		}
	}
}

func TestAmendUnknownOrder(t *testing.T) {
	engine := mustEngine(t)

	_, err := engine.Amend("BTC-USDT", 404, 100, 1)
	if !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("Amend() error = %v, want ErrOrderNotFound", err)
	}
}

func TestSnapshotReturnsAggregatedDepth(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideBuy, Price: 99, Quantity: 2})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 3})
	mustProcess(t, engine, Order{ID: 102, Symbol: "BTC-USDT", Side: SideBuy, Price: 100, Quantity: 4})
	mustProcess(t, engine, Order{ID: 200, Symbol: "BTC-USDT", Side: SideSell, Price: 101, Quantity: 5})

	snapshot := engine.Snapshot(1)
	if snapshot.Symbol != "BTC-USDT" {
		t.Fatalf("symbol = %s, want BTC-USDT", snapshot.Symbol)
	}
	if len(snapshot.Bids) != 1 || snapshot.Bids[0] != (BookLevel{Price: 100, Quantity: 7, OrderCount: 2}) {
		t.Fatalf("bids = %+v, want best aggregated bid", snapshot.Bids)
	}
	if len(snapshot.Asks) != 1 || snapshot.Asks[0] != (BookLevel{Price: 101, Quantity: 5, OrderCount: 1}) {
		t.Fatalf("asks = %+v, want best ask", snapshot.Asks)
	}
}

func TestSnapshotEmptyAndSingleSidedBook(t *testing.T) {
	engine := mustEngine(t)
	empty := engine.Snapshot(10)
	if len(empty.Bids) != 0 || len(empty.Asks) != 0 {
		t.Fatalf("empty snapshot = %+v", empty)
	}

	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideBuy, Price: 99, Quantity: 2})
	snapshot := engine.Snapshot(10)
	if len(snapshot.Bids) != 1 || len(snapshot.Asks) != 0 {
		t.Fatalf("single sided snapshot = %+v", snapshot)
	}
}

func TestOrderPosition(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})
	mustProcess(t, engine, Order{ID: 101, Symbol: "BTC-USDT", Side: SideSell, Price: 100, Quantity: 2})

	position, err := engine.OrderPosition("BTC-USDT", 101)
	if err != nil {
		t.Fatalf("OrderPosition() error = %v", err)
	}
	if position.OrderID != 101 || position.Side != SideSell || position.Price != 100 || position.Position != 2 || position.RemainingQty != 2 {
		t.Fatalf("position = %+v", position)
	}
}

func TestSnapshotDoesNotExposeMutableBook(t *testing.T) {
	engine := mustEngine(t)
	mustProcess(t, engine, Order{ID: 100, Symbol: "BTC-USDT", Side: SideBuy, Price: 99, Quantity: 2})

	snapshot := engine.Snapshot(10)
	snapshot.Bids[0].Quantity = 999

	fresh := engine.Snapshot(10)
	if fresh.Bids[0].Quantity != 2 {
		t.Fatalf("fresh snapshot = %+v, want original quantity 2", fresh)
	}
}
