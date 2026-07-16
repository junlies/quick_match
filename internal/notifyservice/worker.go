package notifyservice

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/summer/quick_match/internal/messaging"
)

type OwnerProvider interface {
	UserIDForOrder(context.Context, int64) (int64, error)
}

type Worker struct {
	consumer      messaging.Consumer
	producer      messaging.Producer
	ownerProvider OwnerProvider
}

func NewWorker(consumer messaging.Consumer, producer messaging.Producer, ownerProvider OwnerProvider) *Worker {
	return &Worker{consumer: consumer, producer: producer, ownerProvider: ownerProvider}
}

func (w *Worker) Run(ctx context.Context) error {
	if w.consumer == nil {
		return fmt.Errorf("notify consumer is nil")
	}
	if w.producer == nil {
		return fmt.Errorf("notify producer is nil")
	}
	if w.ownerProvider == nil {
		return fmt.Errorf("notify owner provider is nil")
	}

	return w.consumer.Consume(ctx, messaging.TopicMatchResults, func(ctx context.Context, message messaging.Message) error {
		result, err := decodeMatchResult(message.Value)
		if err != nil {
			return err
		}
		takerUserID, err := w.ownerProvider.UserIDForOrder(ctx, result.TakerOrderID)
		if err != nil {
			return err
		}
		makerUserID, err := w.ownerProvider.UserIDForOrder(ctx, result.MakerOrderID)
		if err != nil {
			return err
		}

		notifications := []messaging.UserTradeNotification{
			userNotification(result, takerUserID, result.TakerOrderID, result.MakerOrderID),
			userNotification(result, makerUserID, result.MakerOrderID, result.TakerOrderID),
		}
		for _, notification := range notifications {
			if err := w.producer.Publish(ctx, messaging.TopicUserNotifications, messaging.UserNotificationMessageKey(notification.UserID), notification); err != nil {
				return err
			}
		}

		return nil
	})
}

func (w *Worker) RunOrderStateEvents(ctx context.Context) error {
	if w.consumer == nil {
		return fmt.Errorf("notify consumer is nil")
	}
	if w.producer == nil {
		return fmt.Errorf("notify producer is nil")
	}

	return w.consumer.Consume(ctx, messaging.TopicOrderEvents, func(ctx context.Context, message messaging.Message) error {
		event, err := decodeOrderStateEvent(message.Value)
		if err != nil {
			return err
		}
		notification := userOrderStateNotification(event)
		return w.producer.Publish(ctx, messaging.TopicUserNotifications, messaging.UserNotificationMessageKey(notification.UserID), notification)
	})
}

func userNotification(result messaging.MatchResult, userID int64, orderID int64, counterOrderID int64) messaging.UserTradeNotification {
	return messaging.UserTradeNotification{
		SchemaVersion:   messaging.CurrentSchemaVersion,
		EventID:         fmt.Sprintf("trade:%d:%d", result.DealID, orderID),
		EventType:       messaging.EventUserTradeNotification,
		UserID:          userID,
		DealID:          result.DealID,
		Symbol:          result.Symbol,
		OrderID:         orderID,
		CounterOrderID:  counterOrderID,
		Price:           result.Price,
		Quantity:        result.Quantity,
		QuoteAmount:     result.QuoteAmount,
		CreatedAtMillis: result.CreatedAtMillis,
	}
}

func userOrderStateNotification(event messaging.OrderStateEvent) messaging.UserOrderStateNotification {
	return messaging.UserOrderStateNotification{
		SchemaVersion:       messaging.CurrentSchemaVersion,
		EventID:             fmt.Sprintf("order_state:%s:%d", event.EventID, event.UserID),
		EventType:           messaging.EventUserOrderStateNotification,
		UserID:              event.UserID,
		Symbol:              event.Symbol,
		OrderID:             event.OrderID,
		CounterOrderID:      event.CounterOrderID,
		Status:              event.Status,
		Reason:              event.Reason,
		SelfTradePrevention: event.SelfTradePrevention,
		CreatedAtMillis:     event.CreatedAtMillis,
	}
}

func decodeMatchResult(value any) (messaging.MatchResult, error) {
	switch payload := value.(type) {
	case messaging.MatchResult:
		return payload, nil
	case []byte:
		var result messaging.MatchResult
		if err := json.Unmarshal(payload, &result); err != nil {
			return messaging.MatchResult{}, err
		}
		return result, nil
	default:
		return messaging.MatchResult{}, fmt.Errorf("unsupported match result payload type %T", value)
	}
}

func decodeOrderStateEvent(value any) (messaging.OrderStateEvent, error) {
	switch payload := value.(type) {
	case messaging.OrderStateEvent:
		return payload, nil
	case []byte:
		var event messaging.OrderStateEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			return messaging.OrderStateEvent{}, err
		}
		return event, nil
	default:
		return messaging.OrderStateEvent{}, fmt.Errorf("unsupported order state event payload type %T", value)
	}
}
