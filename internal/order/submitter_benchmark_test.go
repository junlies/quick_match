package order

import (
	"context"
	"strconv"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
)

type noopProducer struct{}

func (noopProducer) Publish(context.Context, string, string, any) error {
	return nil
}

func BenchmarkSubmitterSubmitLimitOrder(b *testing.B) {
	submitter := NewSubmitter(NewValidator(testProvider(testSymbol())), noopProducer{})
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		req := validRequest()
		req.OrderID = int64(i + 1)
		if _, err := submitter.SubmitLimitOrder(ctx, req); err != nil {
			b.Fatalf("SubmitLimitOrder() error = %v", err)
		}
	}
}

func BenchmarkSubmitterProducerOnly(b *testing.B) {
	producer := noopProducer{}
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		orderID := int64(i + 1)
		if err := producer.Publish(ctx, messaging.TopicOrders, messaging.OrderMessageKey("BTC-USDT"), messaging.OrderSubmitted{
			EventID:   "order:" + strconv.FormatInt(orderID, 10),
			EventType: messaging.EventOrderSubmitted,
			OrderID:   orderID,
			Symbol:    "BTC-USDT",
			Side:      string(SideBuy),
			Price:     6312345,
			Quantity:  123450,
		}); err != nil {
			b.Fatalf("Publish() error = %v", err)
		}
	}
}
