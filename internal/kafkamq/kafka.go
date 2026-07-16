package kafkamq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/segmentio/kafka-go"
	"github.com/summer/quick_match/internal/messaging"
)

var ErrInvalidConfig = errors.New("invalid kafka config")

type writer interface {
	WriteMessages(context.Context, ...kafka.Message) error
	Close() error
}

type reader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
	Close() error
}

type Producer struct {
	writer writer
}

type Consumer struct {
	reader reader
}

func NewProducer(brokers []string) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("%w: brokers are required", ErrInvalidConfig)
	}

	return NewProducerWithWriter(&kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		MaxAttempts:  5,
	}), nil
}

func NewProducerWithWriter(writer writer) *Producer {
	return &Producer{writer: writer}
}

func (p *Producer) Publish(ctx context.Context, topic string, key string, value any) error {
	if p.writer == nil {
		return fmt.Errorf("%w: writer is nil", ErrInvalidConfig)
	}

	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return p.writer.WriteMessages(ctx, kafka.Message{
		Topic: topic,
		Key:   []byte(key),
		Value: payload,
	})
}

func (p *Producer) Close() error {
	if p.writer == nil {
		return nil
	}
	return p.writer.Close()
}

func NewConsumer(brokers []string, topic string, groupID string) (*Consumer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("%w: brokers are required", ErrInvalidConfig)
	}
	if topic == "" {
		return nil, fmt.Errorf("%w: topic is required", ErrInvalidConfig)
	}
	if groupID == "" {
		return nil, fmt.Errorf("%w: group id is required", ErrInvalidConfig)
	}

	return NewConsumerWithReader(kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        groupID,
		MinBytes:       1,
		MaxBytes:       10e6,
		CommitInterval: 0,
	})), nil
}

func NewConsumerWithReader(reader reader) *Consumer {
	return &Consumer{reader: reader}
}

func (c *Consumer) Consume(ctx context.Context, topic string, handler messaging.Handler) error {
	if c.reader == nil {
		return fmt.Errorf("%w: reader is nil", ErrInvalidConfig)
	}
	if handler == nil {
		return fmt.Errorf("%w: handler is nil", ErrInvalidConfig)
	}

	for {
		message, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}
		if message.Topic != topic {
			continue
		}

		if err := handler(ctx, messaging.Message{
			Topic: message.Topic,
			Key:   string(message.Key),
			Value: message.Value,
		}); err != nil {
			return err
		}
		if err := c.reader.CommitMessages(ctx, message); err != nil {
			return err
		}
	}
}

func (c *Consumer) Close() error {
	if c.reader == nil {
		return nil
	}
	return c.reader.Close()
}
