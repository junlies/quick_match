package notifyservice

import (
	"context"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
)

type fakeConsumer struct {
	message messaging.Message
}

type fakeProducer struct {
	messages []publishedMessage
}

type fakeOwnerProvider struct {
	owners map[int64]int64
	err    error
}

type publishedMessage struct {
	topic string
	key   string
	value any
}

func (c fakeConsumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	return handler(ctx, c.message)
}

func (p *fakeProducer) Publish(_ context.Context, topic string, key string, value any) error {
	p.messages = append(p.messages, publishedMessage{topic: topic, key: key, value: value})
	return nil
}

func (p fakeOwnerProvider) UserIDForOrder(_ context.Context, orderID int64) (int64, error) {
	if p.err != nil {
		return 0, p.err
	}
	return p.owners[orderID], nil
}

func TestWorkerPublishesUserTradeNotifications(t *testing.T) {
	result := messaging.MatchResult{
		EventID:      "deal:9001",
		EventType:    messaging.EventMatchResult,
		DealID:       9001,
		Symbol:       "BTC-USDT",
		TakerOrderID: 1002,
		MakerOrderID: 1001,
		Price:        100,
		Quantity:     2,
		QuoteAmount:  "200",
	}
	producer := &fakeProducer{}
	worker := NewWorker(
		fakeConsumer{message: messaging.Message{Topic: messaging.TopicMatchResults, Key: "k", Value: result}},
		producer,
		fakeOwnerProvider{owners: map[int64]int64{1002: 10, 1001: 20}},
	)

	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(producer.messages) != 2 {
		t.Fatalf("published messages = %d, want 2", len(producer.messages))
	}
	want := []messaging.UserTradeNotification{
		{SchemaVersion: messaging.CurrentSchemaVersion, EventID: "trade:9001:1002", EventType: messaging.EventUserTradeNotification, UserID: 10, DealID: 9001, Symbol: "BTC-USDT", OrderID: 1002, CounterOrderID: 1001, Price: 100, Quantity: 2, QuoteAmount: "200"},
		{SchemaVersion: messaging.CurrentSchemaVersion, EventID: "trade:9001:1001", EventType: messaging.EventUserTradeNotification, UserID: 20, DealID: 9001, Symbol: "BTC-USDT", OrderID: 1001, CounterOrderID: 1002, Price: 100, Quantity: 2, QuoteAmount: "200"},
	}
	for i := range want {
		if producer.messages[i].topic != messaging.TopicUserNotifications {
			t.Fatalf("message[%d] topic = %s", i, producer.messages[i].topic)
		}
		if producer.messages[i].key != messaging.UserNotificationMessageKey(want[i].UserID) {
			t.Fatalf("message[%d] key = %s", i, producer.messages[i].key)
		}
		got, ok := producer.messages[i].value.(messaging.UserTradeNotification)
		if !ok {
			t.Fatalf("message[%d] value = %T", i, producer.messages[i].value)
		}
		if got != want[i] {
			t.Fatalf("message[%d] = %+v, want %+v", i, got, want[i])
		}
	}
}

func TestWorkerPropagatesOwnerError(t *testing.T) {
	ownerErr := errors.New("owner store unavailable")
	worker := NewWorker(
		fakeConsumer{message: messaging.Message{Topic: messaging.TopicMatchResults, Key: "k", Value: messaging.MatchResult{EventType: messaging.EventMatchResult, DealID: 9001, Symbol: "BTC-USDT", TakerOrderID: 1002, MakerOrderID: 1001, Price: 100, Quantity: 2}}},
		&fakeProducer{},
		fakeOwnerProvider{err: ownerErr},
	)

	err := worker.Run(context.Background())
	if !errors.Is(err, ownerErr) {
		t.Fatalf("Run() error = %v, want owner error", err)
	}
}

func TestWorkerPublishesUserOrderStateNotification(t *testing.T) {
	event := messaging.OrderStateEvent{
		EventID:             "order_state:cancel:1001",
		EventType:           messaging.EventOrderStateChanged,
		Symbol:              "BTC-USDT",
		OrderID:             1001,
		UserID:              20,
		Status:              "CANCELED",
		Reason:              "cancel_requested",
		SelfTradePrevention: "",
		CreatedAtMillis:     1234,
	}
	producer := &fakeProducer{}
	worker := NewWorker(
		fakeConsumer{message: messaging.Message{Topic: messaging.TopicOrderEvents, Key: "k", Value: event}},
		producer,
		nil,
	)

	if err := worker.RunOrderStateEvents(context.Background()); err != nil {
		t.Fatalf("RunOrderStateEvents() error = %v", err)
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	message := producer.messages[0]
	if message.topic != messaging.TopicUserNotifications || message.key != messaging.UserNotificationMessageKey(20) {
		t.Fatalf("message topic/key = %s/%s", message.topic, message.key)
	}
	got, ok := message.value.(messaging.UserOrderStateNotification)
	if !ok {
		t.Fatalf("message value = %T, want UserOrderStateNotification", message.value)
	}
	if got.EventType != messaging.EventUserOrderStateNotification ||
		got.UserID != 20 ||
		got.OrderID != 1001 ||
		got.Status != "CANCELED" ||
		got.Reason != "cancel_requested" {
		t.Fatalf("notification = %+v", got)
	}
}
