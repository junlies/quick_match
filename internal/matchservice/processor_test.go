package matchservice

import (
	"context"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/messaging"
)

type fakeIDGenerator struct {
	next int64
	err  error
}

func (g *fakeIDGenerator) NextID() (int64, error) {
	if g.err != nil {
		return 0, g.err
	}
	g.next++
	return g.next, nil
}

func TestProcessorRejectsOtherSymbols(t *testing.T) {
	processor := newTestProcessor(t)
	event := validOrderEvent()
	event.Symbol = "ETH-USDT"

	_, err := processor.ProcessOrder(context.Background(), event)
	if !errors.Is(err, ErrSymbolMismatch) {
		t.Fatalf("ProcessOrder() error = %v, want ErrSymbolMismatch", err)
	}
}

func TestProcessorProcessesSingleSymbolOrderBook(t *testing.T) {
	processor := newTestProcessor(t)

	makerOutput, err := processor.ProcessOrder(context.Background(), validOrderEvent())
	if err != nil {
		t.Fatalf("maker ProcessOrder() error = %v", err)
	}
	if len(makerOutput.Results) != 0 {
		t.Fatalf("maker results = %d, want 0", len(makerOutput.Results))
	}
	if makerOutput.OrderID != 1001 || makerOutput.Status != string(matchcore.OrderStatusNew) || makerOutput.RemainingQty != 2 {
		t.Fatalf("maker output = %+v", makerOutput)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.Side = "BUY"
	taker.Price = 110
	taker.Quantity = 2
	takerOutput, err := processor.ProcessOrder(context.Background(), taker)
	if err != nil {
		t.Fatalf("taker ProcessOrder() error = %v", err)
	}
	if takerOutput.OrderID != 1002 || takerOutput.Status != string(matchcore.OrderStatusFilled) || takerOutput.RemainingQty != 0 {
		t.Fatalf("taker output = %+v", takerOutput)
	}
	if len(takerOutput.Results) != 1 {
		t.Fatalf("results len = %d, want 1", len(takerOutput.Results))
	}

	result := takerOutput.Results[0]
	if result.EventID != "deal:9001" ||
		result.EventType != messaging.EventMatchResult ||
		result.Sequence == 0 ||
		result.DealID != 9001 ||
		result.Symbol != "BTC-USDT" ||
		result.TakerOrderID != 1002 ||
		result.MakerOrderID != 1001 ||
		result.TakerLiquidityRole != "TAKER" ||
		result.MakerLiquidityRole != "MAKER" ||
		result.Price != 100 ||
		result.Quantity != 2 {
		t.Fatalf("match result = %+v", result)
	}
}

func TestProcessorAppliesSelfTradePrevention(t *testing.T) {
	processor := newTestProcessor(t)
	maker := validOrderEvent()
	maker.UserID = 42
	if _, err := processor.ProcessOrder(context.Background(), maker); err != nil {
		t.Fatalf("maker ProcessOrder() error = %v", err)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.UserID = 42
	taker.Side = "BUY"
	taker.Price = 100
	taker.Quantity = 2
	taker.SelfTradePrevention = string(matchcore.SelfTradePreventionCancelTaker)

	output, err := processor.ProcessOrder(context.Background(), taker)
	if err != nil {
		t.Fatalf("taker ProcessOrder() error = %v", err)
	}
	if output.Status != string(matchcore.OrderStatusCanceled) || output.RemainingQty != 2 || len(output.Results) != 0 {
		t.Fatalf("output = %+v, want canceled taker with no match results", output)
	}
	if len(output.STPResults) != 1 || output.STPResults[0].MakerOrderID != 1001 {
		t.Fatalf("STP results = %+v, want maker 1001", output.STPResults)
	}
	if len(output.OrderEvents) != 1 ||
		output.OrderEvents[0].EventType != messaging.EventOrderStateChanged ||
		output.OrderEvents[0].OrderID != 1002 ||
		output.OrderEvents[0].CounterOrderID != 1001 {
		t.Fatalf("order events = %+v, want STP taker cancel event", output.OrderEvents)
	}
}

func TestProcessorAppliesAccountGroupSelfTradePrevention(t *testing.T) {
	processor := newTestProcessor(t)
	maker := validOrderEvent()
	maker.UserID = 42
	maker.AccountGroupID = 9001
	if _, err := processor.ProcessOrder(context.Background(), maker); err != nil {
		t.Fatalf("maker ProcessOrder() error = %v", err)
	}

	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.UserID = 43
	taker.AccountGroupID = 9001
	taker.Side = "BUY"
	taker.Price = 100
	taker.Quantity = 2
	taker.SelfTradePrevention = string(matchcore.SelfTradePreventionCancelTaker)

	output, err := processor.ProcessOrder(context.Background(), taker)
	if err != nil {
		t.Fatalf("taker ProcessOrder() error = %v", err)
	}
	if output.Status != string(matchcore.OrderStatusCanceled) || len(output.Results) != 0 || len(output.STPResults) != 1 {
		t.Fatalf("output = %+v, want account group STP", output)
	}
}

func TestProcessorCancelsRestingOrder(t *testing.T) {
	processor := newTestProcessor(t)
	maker := validOrderEvent()
	if _, err := processor.ProcessOrder(context.Background(), maker); err != nil {
		t.Fatalf("maker ProcessOrder() error = %v", err)
	}

	output, err := processor.ProcessCancel(context.Background(), messaging.OrderCancelRequested{
		EventID:   "cancel:1001",
		EventType: messaging.EventOrderCancelRequested,
		OrderID:   1001,
		UserID:    42,
		Symbol:    "BTC-USDT",
	})
	if err != nil {
		t.Fatalf("ProcessCancel() error = %v", err)
	}
	if output.Status != string(matchcore.OrderStatusCanceled) || output.RemainingQty != 2 || len(output.OrderEvents) != 1 {
		t.Fatalf("output = %+v, want canceled order event", output)
	}

	duplicate, err := processor.ProcessCancel(context.Background(), messaging.OrderCancelRequested{
		EventID:   "cancel:1001",
		EventType: messaging.EventOrderCancelRequested,
		OrderID:   1001,
		UserID:    42,
		Symbol:    "BTC-USDT",
	})
	if err != nil {
		t.Fatalf("duplicate ProcessCancel() error = %v", err)
	}
	if duplicate.Status != output.Status || len(duplicate.OrderEvents) != 1 || duplicate.OrderEvents[0].EventID != output.OrderEvents[0].EventID {
		t.Fatalf("duplicate output = %+v, want same idempotent output %+v", duplicate, output)
	}
}

func TestProcessorAmendsRestingOrder(t *testing.T) {
	processor := newTestProcessor(t)
	maker := validOrderEvent()
	if _, err := processor.ProcessOrder(context.Background(), maker); err != nil {
		t.Fatalf("maker ProcessOrder() error = %v", err)
	}

	output, err := processor.ProcessAmend(context.Background(), messaging.OrderAmendRequested{
		EventID:   "amend:1001",
		EventType: messaging.EventOrderAmendRequested,
		OrderID:   1001,
		UserID:    42,
		Symbol:    "BTC-USDT",
		Price:     101,
		Quantity:  2,
	})
	if err != nil {
		t.Fatalf("ProcessAmend() error = %v", err)
	}
	if output.Status != string(matchcore.OrderStatusNew) || output.RemainingQty != 2 || len(output.OrderEvents) != 1 {
		t.Fatalf("output = %+v, want amended order event", output)
	}

	duplicate, err := processor.ProcessAmend(context.Background(), messaging.OrderAmendRequested{
		EventID:   "amend:1001",
		EventType: messaging.EventOrderAmendRequested,
		OrderID:   1001,
		UserID:    42,
		Symbol:    "BTC-USDT",
		Price:     101,
		Quantity:  2,
	})
	if err != nil {
		t.Fatalf("duplicate ProcessAmend() error = %v", err)
	}
	if duplicate.Status != output.Status || len(duplicate.OrderEvents) != 1 || duplicate.OrderEvents[0].EventID != output.OrderEvents[0].EventID {
		t.Fatalf("duplicate output = %+v, want same idempotent output %+v", duplicate, output)
	}
}

func TestProcessorExposesOrderBookSnapshotAndPosition(t *testing.T) {
	processor := newTestProcessor(t)
	if _, err := processor.ProcessOrder(context.Background(), validOrderEvent()); err != nil {
		t.Fatalf("ProcessOrder() error = %v", err)
	}

	snapshot := processor.OrderBookSnapshot(10)
	if len(snapshot.Asks) != 1 || snapshot.Asks[0].Price != 100 || snapshot.Asks[0].Quantity != 2 {
		t.Fatalf("snapshot = %+v, want one ask level", snapshot)
	}
	position, err := processor.OrderPosition(1001)
	if err != nil {
		t.Fatalf("OrderPosition() error = %v", err)
	}
	if position.OrderID != 1001 || position.Position != 1 {
		t.Fatalf("position = %+v, want first order", position)
	}
}

func TestProcessorPropagatesDealIDGeneratorError(t *testing.T) {
	processor := newTestProcessor(t)
	if _, err := processor.ProcessOrder(context.Background(), validOrderEvent()); err != nil {
		t.Fatalf("maker ProcessOrder() error = %v", err)
	}

	generatorErr := errors.New("snowflake unavailable")
	processor.dealIDGenerator = &fakeIDGenerator{err: generatorErr}
	taker := validOrderEvent()
	taker.OrderID = 1002
	taker.Side = "BUY"

	_, err := processor.ProcessOrder(context.Background(), taker)
	if !errors.Is(err, generatorErr) {
		t.Fatalf("ProcessOrder() error = %v, want generator error", err)
	}
	if !errors.Is(err, ErrDealIDGenerator) {
		t.Fatalf("ProcessOrder() error = %v, want ErrDealIDGenerator", err)
	}
}

func newTestProcessor(t *testing.T) *Processor {
	t.Helper()

	engine, err := matchcore.NewEngine(matchcore.SymbolSpec{
		Symbol:   "BTC-USDT",
		TickSize: 1,
		LotSize:  1,
	})
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}

	processor, err := NewProcessor("BTC-USDT", engine, &fakeIDGenerator{next: 9000})
	if err != nil {
		t.Fatalf("NewProcessor() error = %v", err)
	}
	return processor
}

func validOrderEvent() messaging.OrderSubmitted {
	return messaging.OrderSubmitted{
		EventID:   "order:1001",
		EventType: messaging.EventOrderSubmitted,
		OrderID:   1001,
		Symbol:    "BTC-USDT",
		Side:      "SELL",
		Price:     100,
		Quantity:  2,
	}
}
