package matchcore

import "errors"

var (
	ErrSymbolMismatch = errors.New("symbol mismatch")
	ErrInvalidOrder   = errors.New("invalid order")
)

type SymbolSpec struct {
	Symbol     string
	BaseAsset  string
	QuoteAsset string
	PriceScale int64
	QtyScale   int64
	TickSize   int64
	LotSize    int64
}

type Side string

const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"
)

type OrderStatus string

const (
	OrderStatusNew           OrderStatus = "NEW"
	OrderStatusPartialFilled OrderStatus = "PARTIAL_FILLED"
	OrderStatusFilled        OrderStatus = "FILLED"
)

type Order struct {
	ID           int64
	Symbol       string
	Side         Side
	Price        int64
	Quantity     int64
	RemainingQty int64
}

type Deal struct {
	TakerOrderID int64
	MakerOrderID int64
	Symbol       string
	Price        int64
	Quantity     int64
}

type ProcessResult struct {
	OrderID      int64
	Status       OrderStatus
	RemainingQty int64
	Deals        []Deal
}
