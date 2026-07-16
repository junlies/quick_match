package matchservice

import (
	"context"
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/messaging"
)

type fakeProducer struct {
	err      error
	messages []publishedMessage
}

type publishedMessage struct {
	topic string
	key   string
	value any
}

func (p *fakeProducer) Publish(_ context.Context, topic string, key string, value any) error {
	if p.err != nil {
		return p.err
	}
	p.messages = append(p.messages, publishedMessage{topic: topic, key: key, value: value})
	return nil
}

func TestPublishMatchResults(t *testing.T) {
	producer := &fakeProducer{}
	results := []messaging.MatchResult{
		{EventID: "deal:1", EventType: messaging.EventMatchResult, DealID: 1, Symbol: "ABC-USD"},
		{EventID: "deal:2", EventType: messaging.EventMatchResult, DealID: 2, Symbol: "ABC-USD"},
	}

	err := PublishMatchResults(context.Background(), producer, results)
	if err != nil {
		t.Fatalf("PublishMatchResults() error = %v", err)
	}
	if len(producer.messages) != 2 {
		t.Fatalf("published messages = %d, want 2", len(producer.messages))
	}
	for i, message := range producer.messages {
		result := results[i]
		if message.topic != messaging.TopicMatchResults ||
			message.key != messaging.MatchResultMessageKey(result.Symbol, result.DealID) ||
			message.value != result {
			t.Fatalf("message[%d] = %+v, want result %+v", i, message, result)
		}
	}
}

func TestPublishMatchResultsWrapsProducerError(t *testing.T) {
	producerErr := errors.New("kafka unavailable")
	err := PublishMatchResults(context.Background(), &fakeProducer{err: producerErr}, []messaging.MatchResult{
		{EventID: "deal:1", EventType: messaging.EventMatchResult, DealID: 1, Symbol: "ABC-USD"},
	})
	if !errors.Is(err, producerErr) {
		t.Fatalf("PublishMatchResults() error = %v, want producer error", err)
	}
	if !errors.Is(err, ErrProducer) {
		t.Fatalf("PublishMatchResults() error = %v, want ErrProducer", err)
	}
}

func TestPublishMatchResultsRejectsNilProducerWithResults(t *testing.T) {
	err := PublishMatchResults(context.Background(), nil, []messaging.MatchResult{
		{EventID: "deal:1", EventType: messaging.EventMatchResult, DealID: 1, Symbol: "ABC-USD"},
	})
	if !errors.Is(err, ErrProducer) {
		t.Fatalf("PublishMatchResults() error = %v, want ErrProducer", err)
	}
}

func TestPublishOrderStateEvents(t *testing.T) {
	producer := &fakeProducer{}
	events := []messaging.OrderStateEvent{
		{EventID: "order_state:1", EventType: messaging.EventOrderStateChanged, Symbol: "ABC-USD", OrderID: 1001},
	}

	err := PublishOrderStateEvents(context.Background(), producer, events)
	if err != nil {
		t.Fatalf("PublishOrderStateEvents() error = %v", err)
	}
	if len(producer.messages) != 1 {
		t.Fatalf("published messages = %d, want 1", len(producer.messages))
	}
	message := producer.messages[0]
	if message.topic != messaging.TopicOrderEvents ||
		message.key != messaging.OrderStateEventMessageKey("ABC-USD", 1001) ||
		message.value != events[0] {
		t.Fatalf("message = %+v, want event %+v", message, events[0])
	}
}
