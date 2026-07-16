package messaging

import (
	"context"
	"testing"
)

type fakeProducer struct{}

func (fakeProducer) Publish(context.Context, string, string, any) error {
	return nil
}

type fakeConsumer struct{}

func (fakeConsumer) Consume(context.Context, string, Handler) error {
	return nil
}

func TestTopicNames(t *testing.T) {
	tests := map[string]string{
		"orders":              TopicOrders,
		"match_results":       TopicMatchResults,
		"settlement_requests": TopicSettlementRequests,
	}

	want := map[string]string{
		"orders":              "quick_match.orders",
		"match_results":       "quick_match.match_results",
		"settlement_requests": "quick_match.settlement_requests",
	}

	for name, got := range tests {
		if got != want[name] {
			t.Fatalf("%s topic = %q, want %q", name, got, want[name])
		}
	}
}

func TestMessageKeys(t *testing.T) {
	if key := OrderMessageKey("BTC-USDT"); key != "symbol:BTC-USDT" {
		t.Fatalf("OrderMessageKey() = %q", key)
	}
	if key := MatchResultMessageKey("BTC-USDT", 123); key != "symbol:BTC-USDT:deal:123" {
		t.Fatalf("MatchResultMessageKey() = %q", key)
	}
	if key := SettlementMessageKey("BTC-USDT", 123); key != "symbol:BTC-USDT:deal:123" {
		t.Fatalf("SettlementMessageKey() = %q", key)
	}
	if OrderMessageKey("BTC-USDT") != OrderMessageKey("BTC-USDT") {
		t.Fatal("same symbol order commands must use the same key")
	}
	if OrderMessageKey("BTC-USDT") == OrderMessageKey("ETH-USDT") {
		t.Fatal("different symbols should not be forced to the same key")
	}
}

func TestOrderSubmittedFields(t *testing.T) {
	event := OrderSubmitted{
		SchemaVersion:   CurrentSchemaVersion,
		EventID:         "evt-1",
		EventType:       EventOrderSubmitted,
		OrderID:         100,
		UserID:          200,
		Symbol:          "BTC-USDT",
		Side:            "BUY",
		Price:           10000,
		Quantity:        20,
		CreatedAtMillis: 123456789,
	}

	if event.SchemaVersion != CurrentSchemaVersion || event.EventType != EventOrderSubmitted || event.OrderID != 100 || event.Symbol != "BTC-USDT" {
		t.Fatalf("event = %+v", event)
	}
}

func TestMatchResultFields(t *testing.T) {
	event := MatchResult{
		SchemaVersion:      CurrentSchemaVersion,
		EventID:            "evt-2",
		EventType:          EventMatchResult,
		Sequence:           10,
		DealID:             300,
		Symbol:             "BTC-USDT",
		TakerOrderID:       100,
		MakerOrderID:       101,
		TakerLiquidityRole: "TAKER",
		MakerLiquidityRole: "MAKER",
		Price:              10000,
		Quantity:           20,
		QuoteAmount:        "200000",
		CreatedAtMillis:    123456789,
	}

	if event.SchemaVersion != CurrentSchemaVersion || event.EventType != EventMatchResult || event.Sequence != 10 || event.DealID != 300 || event.QuoteAmount != "200000" || event.TakerLiquidityRole != "TAKER" || event.MakerLiquidityRole != "MAKER" {
		t.Fatalf("event = %+v", event)
	}
}

func TestSupportedSchemaVersion(t *testing.T) {
	if !SupportedSchemaVersion(CurrentSchemaVersion) || !SupportedSchemaVersion(PreviousSchemaVersion) || SupportedSchemaVersion(99) {
		t.Fatal("SupportedSchemaVersion() returned unexpected result")
	}
}

func TestSettlementRequestFields(t *testing.T) {
	event := SettlementRequest{
		EventID:            "evt-3",
		EventType:          EventSettlementRequest,
		Sequence:           10,
		DealID:             300,
		Symbol:             "BTC-USDT",
		TakerOrderID:       100,
		MakerOrderID:       101,
		TakerLiquidityRole: "TAKER",
		MakerLiquidityRole: "MAKER",
		Price:              10000,
		Quantity:           20,
		QuoteAmount:        "200000",
		CreatedAtMillis:    123456789,
	}

	if event.EventType != EventSettlementRequest || event.DealID != 300 || event.Symbol != "BTC-USDT" {
		t.Fatalf("event = %+v", event)
	}
}

func TestProducerAndConsumerInterfaces(t *testing.T) {
	var _ Producer = fakeProducer{}
	var _ Consumer = fakeConsumer{}
}
