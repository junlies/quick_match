package matchservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
)

var ErrProducer = errors.New("producer error")

func PublishMatchResults(ctx context.Context, producer messaging.Producer, results []messaging.MatchResult) error {
	if len(results) == 0 {
		return nil
	}
	if producer == nil {
		return fmt.Errorf("%w: producer is nil", ErrProducer)
	}

	for _, result := range results {
		key := messaging.MatchResultMessageKey(result.Symbol, result.DealID)
		if err := producer.Publish(ctx, messaging.TopicMatchResults, key, result); err != nil {
			return fmt.Errorf("%w: %w", ErrProducer, err)
		}
	}

	return nil
}

func PublishOrderStateEvents(ctx context.Context, producer messaging.Producer, events []messaging.OrderStateEvent) error {
	if len(events) == 0 {
		return nil
	}
	if producer == nil {
		return fmt.Errorf("%w: producer is nil", ErrProducer)
	}

	for _, event := range events {
		key := messaging.OrderStateEventMessageKey(event.Symbol, event.OrderID)
		if err := producer.Publish(ctx, messaging.TopicOrderEvents, key, event); err != nil {
			return fmt.Errorf("%w: %w", ErrProducer, err)
		}
	}

	return nil
}
