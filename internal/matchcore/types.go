package matchcore

import "errors"

var (
	ErrSymbolMismatch = errors.New("symbol mismatch")
	ErrInvalidOrder   = errors.New("invalid order")
	ErrOrderNotFound  = errors.New("order not found")
)

const (
	RejectReasonPostOnlyWouldTake   = "post_only would take liquidity"
	RejectReasonSelfTradePrevention = "self_trade_prevention"
	RejectReasonSymbolNotTrading    = "symbol_not_trading"
)

type SymbolSpec struct {
	Symbol     string
	BaseAsset  string
	QuoteAsset string
	PriceScale int64
	QtyScale   int64
	TickSize   int64
	LotSize    int64
	Status     SymbolStatus
}

type SymbolStatus string

const (
	SymbolStatusTrading      SymbolStatus = "TRADING"
	SymbolStatusHalted       SymbolStatus = "HALTED"
	SymbolStatusAuctionOpen  SymbolStatus = "AUCTION_OPEN"
	SymbolStatusAuctionClose SymbolStatus = "AUCTION_CLOSE"
	SymbolStatusClosed       SymbolStatus = "CLOSED"
	SymbolStatusDelisted     SymbolStatus = "DELISTED"
)

type Side string

const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"
)

type OrderType string

const (
	OrderTypeLimit  OrderType = "LIMIT"
	OrderTypeMarket OrderType = "MARKET"
)

type TimeInForce string

const (
	TimeInForceGTC TimeInForce = "GTC"
	TimeInForceIOC TimeInForce = "IOC"
	TimeInForceFOK TimeInForce = "FOK"
	TimeInForceGTD TimeInForce = "GTD"
)

type SelfTradePrevention string

const (
	SelfTradePreventionCancelTaker SelfTradePrevention = "CANCEL_TAKER"
	SelfTradePreventionCancelMaker SelfTradePrevention = "CANCEL_MAKER"
	SelfTradePreventionCancelBoth  SelfTradePrevention = "CANCEL_BOTH"
)

type OrderStatus string

const (
	OrderStatusNew           OrderStatus = "NEW"
	OrderStatusPartialFilled OrderStatus = "PARTIAL_FILLED"
	OrderStatusFilled        OrderStatus = "FILLED"
	OrderStatusExpired       OrderStatus = "EXPIRED"
	OrderStatusCanceled      OrderStatus = "CANCELED"
	OrderStatusRejected      OrderStatus = "REJECTED"
)

type Order struct {
	ID                  int64
	Priority            int64
	UserID              int64
	AccountGroupID      int64
	Symbol              string
	Side                Side
	Type                OrderType
	TimeInForce         TimeInForce
	PostOnly            bool
	SelfTradePrevention SelfTradePrevention
	Price               int64
	Quantity            int64
	RemainingQty        int64
	ExpiresAtMillis     int64
}

type Deal struct {
	Sequence     int64
	TakerOrderID int64
	MakerOrderID int64
	Symbol       string
	Price        int64
	Quantity     int64
}

type ProcessResult struct {
	Sequence     int64
	OrderID      int64
	Status       OrderStatus
	RemainingQty int64
	RejectReason string
	Deals        []Deal
	STPResults   []SelfTradePreventionResult
}

type CancelResult struct {
	Sequence     int64
	OrderID      int64
	Status       OrderStatus
	RemainingQty int64
}

type SelfTradePreventionResult struct {
	Sequence            int64
	TakerOrderID        int64
	TakerUserID         int64
	TakerAccountGroupID int64
	MakerOrderID        int64
	MakerUserID         int64
	MakerAccountGroupID int64
	Strategy            SelfTradePrevention
	CanceledTaker       bool
	CanceledMaker       bool
}

type BookLevel struct {
	Price      int64
	Quantity   int64
	OrderCount int
}

type BookSnapshot struct {
	Symbol string
	Bids   []BookLevel
	Asks   []BookLevel
}

type OrderPosition struct {
	OrderID      int64
	Side         Side
	Price        int64
	Position     int
	RemainingQty int64
}

type SnapshotState struct {
	Symbol   string
	Sequence int64
	Bids     []SnapshotLevel
	Asks     []SnapshotLevel
}

type SnapshotLevel struct {
	Price  int64
	Orders []SnapshotOrder
}

type SnapshotOrder struct {
	ID                  int64
	Priority            int64
	UserID              int64
	AccountGroupID      int64
	Symbol              string
	Side                Side
	Type                OrderType
	TimeInForce         TimeInForce
	PostOnly            bool
	SelfTradePrevention SelfTradePrevention
	Price               int64
	Quantity            int64
	RemainingQty        int64
	ExpiresAtMillis     int64
}
