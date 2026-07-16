package runtimekit

import (
	"context"
	"os"
	"os/signal"
)

const (
	FieldService   = "service"
	FieldSymbol    = "symbol"
	FieldOrderID   = "order_id"
	FieldDealID    = "deal_id"
	FieldUserID    = "user_id"
	FieldTopic     = "topic"
	FieldPartition = "partition"
	FieldOffset    = "offset"
	FieldError     = "error"
)

func SignalContext(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, signals...)
}
