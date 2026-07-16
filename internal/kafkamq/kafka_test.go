package kafkamq

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/summer/quick_match/internal/messaging"
)

type fakeWriter struct {
	err      error
	messages []kafka.Message
}

func (w *fakeWriter) WriteMessages(_ context.Context, messages ...kafka.Message) error {
	if w.err != nil {
		return w.err
	}
	w.messages = append(w.messages, messages...)
	return nil
}

func (w *fakeWriter) Close() error {
	return nil
}

type fakeReader struct {
	fetchErr error
	messages []kafka.Message
	commits  []kafka.Message
}

func (r *fakeReader) FetchMessage(ctx context.Context) (kafka.Message, error) {
	if len(r.messages) == 0 {
		return kafka.Message{}, ctx.Err()
	}
	message := r.messages[0]
	r.messages = r.messages[1:]
	return message, r.fetchErr
}

func (r *fakeReader) CommitMessages(_ context.Context, messages ...kafka.Message) error {
	r.commits = append(r.commits, messages...)
	return nil
}

func (r *fakeReader) Close() error {
	return nil
}

func TestProducerPublishJSON(t *testing.T) {
	writer := &fakeWriter{}
	producer := NewProducerWithWriter(writer)

	event := messaging.OrderSubmitted{EventID: "order:1001", EventType: messaging.EventOrderSubmitted, OrderID: 1001}
	if err := producer.Publish(context.Background(), messaging.TopicOrders, "symbol:BTC-USDT", event); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	if len(writer.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(writer.messages))
	}
	message := writer.messages[0]
	if message.Topic != messaging.TopicOrders || string(message.Key) != "symbol:BTC-USDT" {
		t.Fatalf("message topic/key = %s/%s", message.Topic, string(message.Key))
	}
	var got messaging.OrderSubmitted
	if err := json.Unmarshal(message.Value, &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if got.OrderID != 1001 || got.EventType != messaging.EventOrderSubmitted {
		t.Fatalf("message value = %+v", got)
	}
}

func TestConsumerCommitsAfterHandlerSuccess(t *testing.T) {
	reader := &fakeReader{messages: []kafka.Message{{Topic: messaging.TopicOrders, Key: []byte("k"), Value: []byte(`{"ok":true}`)}}}
	consumer := NewConsumerWithReader(reader)
	ctx, cancel := context.WithCancel(context.Background())

	err := consumer.Consume(ctx, messaging.TopicOrders, func(_ context.Context, message messaging.Message) error {
		if message.Topic != messaging.TopicOrders || message.Key != "k" || string(message.Value.([]byte)) != `{"ok":true}` {
			t.Fatalf("message = %+v", message)
		}
		cancel()
		return nil
	})
	if err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if len(reader.commits) != 1 {
		t.Fatalf("commits = %d, want 1", len(reader.commits))
	}
}

func TestConsumerDoesNotCommitAfterHandlerFailure(t *testing.T) {
	reader := &fakeReader{messages: []kafka.Message{{Topic: messaging.TopicOrders, Key: []byte("k"), Value: []byte(`{}`)}}}
	consumer := NewConsumerWithReader(reader)
	handlerErr := errors.New("handler failed")

	err := consumer.Consume(context.Background(), messaging.TopicOrders, func(context.Context, messaging.Message) error {
		return handlerErr
	})
	if !errors.Is(err, handlerErr) {
		t.Fatalf("Consume() error = %v, want handler error", err)
	}
	if len(reader.commits) != 0 {
		t.Fatalf("commits = %d, want 0", len(reader.commits))
	}
}
