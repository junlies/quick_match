package messaging

import (
	"context"
	"fmt"
)

const (
	CurrentSchemaVersion  = 1
	PreviousSchemaVersion = 0
)

const (
	TopicOrders             = "quick_match.orders"
	TopicMatchResults       = "quick_match.match_results"
	TopicOrderEvents        = "quick_match.order_events"
	TopicSettlementRequests = "quick_match.settlement_requests"
	TopicUserNotifications  = "quick_match.user_notifications"
)

const (
	EventOrderSubmitted             = "ORDER_SUBMITTED"
	EventOrderCancelRequested       = "ORDER_CANCEL_REQUESTED"
	EventOrderAmendRequested        = "ORDER_AMEND_REQUESTED"
	EventMatchResult                = "MATCH_RESULT"
	EventOrderStateChanged          = "ORDER_STATE_CHANGED"
	EventSettlementRequest          = "SETTLEMENT_REQUEST"
	EventUserTradeNotification      = "USER_TRADE_NOTIFICATION"
	EventUserOrderStateNotification = "USER_ORDER_STATE_NOTIFICATION"
)

type OrderSubmitted struct {
	SchemaVersion       int
	EventID             string
	EventType           string
	OrderID             int64
	UserID              int64
	AccountGroupID      int64
	ClientRequestID     string
	Symbol              string
	Side                string
	TimeInForce         string
	PostOnly            bool
	SelfTradePrevention string
	Price               int64
	Quantity            int64
	ExpiresAtMillis     int64
	CreatedAtMillis     int64
}

type OrderCancelRequested struct {
	SchemaVersion   int
	EventID         string
	EventType       string
	OrderID         int64
	UserID          int64
	AccountGroupID  int64
	ClientRequestID string
	Symbol          string
	CreatedAtMillis int64
}

type OrderAmendRequested struct {
	SchemaVersion   int
	EventID         string
	EventType       string
	OrderID         int64
	UserID          int64
	AccountGroupID  int64
	ClientRequestID string
	Symbol          string
	Price           int64
	Quantity        int64
	CreatedAtMillis int64
}

type MatchResult struct {
	SchemaVersion      int
	EventID            string
	EventType          string
	Sequence           int64
	DealID             int64
	Symbol             string
	TakerOrderID       int64
	MakerOrderID       int64
	TakerLiquidityRole string
	MakerLiquidityRole string
	Price              int64
	Quantity           int64
	QuoteAmount        string
	CreatedAtMillis    int64
}

type OrderStateEvent struct {
	SchemaVersion       int
	EventID             string
	EventType           string
	Sequence            int64
	Symbol              string
	OrderID             int64
	UserID              int64
	AccountGroupID      int64
	CounterOrderID      int64
	Status              string
	Reason              string
	SelfTradePrevention string
	CreatedAtMillis     int64
}

type SettlementRequest struct {
	SchemaVersion      int
	EventID            string
	EventType          string
	Sequence           int64
	DealID             int64
	Symbol             string
	TakerOrderID       int64
	MakerOrderID       int64
	TakerLiquidityRole string
	MakerLiquidityRole string
	Price              int64
	Quantity           int64
	QuoteAmount        string
	CreatedAtMillis    int64
}

type UserTradeNotification struct {
	SchemaVersion   int
	EventID         string
	EventType       string
	UserID          int64
	DealID          int64
	Symbol          string
	OrderID         int64
	CounterOrderID  int64
	Price           int64
	Quantity        int64
	QuoteAmount     string
	CreatedAtMillis int64
}

type UserOrderStateNotification struct {
	SchemaVersion       int
	EventID             string
	EventType           string
	UserID              int64
	Symbol              string
	OrderID             int64
	CounterOrderID      int64
	Status              string
	Reason              string
	SelfTradePrevention string
	CreatedAtMillis     int64
}

type Message struct {
	Topic     string
	Key       string
	Partition int
	Offset    int64
	Value     any
}

type Handler func(ctx context.Context, message Message) error

type Producer interface {
	Publish(ctx context.Context, topic string, key string, value any) error
}

type Consumer interface {
	Consume(ctx context.Context, topic string, handler Handler) error
}

func OrderMessageKey(symbol string) string {
	return "symbol:" + symbol
}

func SupportedSchemaVersion(version int) bool {
	return version == CurrentSchemaVersion || version == PreviousSchemaVersion
}

func MatchResultMessageKey(symbol string, dealID int64) string {
	return eventBySymbolAndDealKey(symbol, dealID)
}

func OrderStateEventMessageKey(symbol string, orderID int64) string {
	return fmt.Sprintf("symbol:%s:order:%d", symbol, orderID)
}

func SettlementMessageKey(symbol string, dealID int64) string {
	return eventBySymbolAndDealKey(symbol, dealID)
}

func UserNotificationMessageKey(userID int64) string {
	return fmt.Sprintf("user:%d", userID)
}

func eventBySymbolAndDealKey(symbol string, dealID int64) string {
	return fmt.Sprintf("symbol:%s:deal:%d", symbol, dealID)
}
