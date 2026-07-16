package model

import (
	"time"

	"gorm.io/gorm"
)

type OrderStatus string

const (
	OrderStatusNew           OrderStatus = "NEW"
	OrderStatusPartialFilled OrderStatus = "PARTIAL_FILLED"
	OrderStatusFilled        OrderStatus = "FILLED"
	OrderStatusCanceled      OrderStatus = "CANCELED"
	OrderStatusRejected      OrderStatus = "REJECTED"
	OrderStatusExpired       OrderStatus = "EXPIRED"
)

type Order struct {
	ID                  int64     `gorm:"primaryKey;column:id"`
	UserID              int64     `gorm:"column:user_id;not null;index:idx_orders_user_id"`
	AccountGroupID      int64     `gorm:"column:account_group_id;not null;default:0;index:idx_orders_account_group_id"`
	Symbol              string    `gorm:"column:symbol;size:32;not null;index:idx_orders_symbol_status,priority:1"`
	Side                string    `gorm:"column:side;size:8;not null"`
	TimeInForce         string    `gorm:"column:time_in_force;size:8;not null"`
	PostOnly            bool      `gorm:"column:post_only;not null;default:false"`
	SelfTradePrevention string    `gorm:"column:self_trade_prevention;size:24;not null;default:'CANCEL_TAKER'"`
	Price               int64     `gorm:"column:price;not null"`
	Quantity            int64     `gorm:"column:quantity;not null"`
	RemainingQty        int64     `gorm:"column:remaining_qty;not null"`
	ExpiresAtMillis     int64     `gorm:"column:expires_at_millis;not null;default:0"`
	Status              string    `gorm:"column:status;size:24;not null;index:idx_orders_symbol_status,priority:2"`
	CreatedAt           time.Time `gorm:"column:created_at;not null;index:idx_orders_symbol_status,priority:3"`
	UpdatedAt           time.Time `gorm:"column:updated_at;not null"`
}

func (Order) TableName() string {
	return "orders"
}

func CanTransitionOrderStatus(from, to OrderStatus) bool {
	switch from {
	case OrderStatusNew:
		return to == OrderStatusPartialFilled ||
			to == OrderStatusFilled ||
			to == OrderStatusCanceled ||
			to == OrderStatusRejected ||
			to == OrderStatusExpired
	case OrderStatusPartialFilled:
		return to == OrderStatusFilled ||
			to == OrderStatusCanceled ||
			to == OrderStatusExpired
	default:
		return false
	}
}

func OpenOrderStatuses() []OrderStatus {
	return []OrderStatus{OrderStatusNew, OrderStatusPartialFilled}
}

func ScopeOpenOrders(symbol string) func(*gorm.DB) *gorm.DB {
	statuses := OpenOrderStatuses()
	statusValues := make([]string, 0, len(statuses))
	for _, status := range statuses {
		statusValues = append(statusValues, string(status))
	}

	return func(db *gorm.DB) *gorm.DB {
		return db.Where("symbol = ?", symbol).Where("status IN ?", statusValues).Order("created_at ASC").Order("id ASC")
	}
}
