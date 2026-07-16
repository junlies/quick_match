package model

import "time"

type FundFreezeStatus string

const (
	FundFreezeStatusFrozen   FundFreezeStatus = "FROZEN"
	FundFreezeStatusReleased FundFreezeStatus = "RELEASED"
)

type FundFreeze struct {
	ID             uint      `gorm:"primaryKey;column:id"`
	IdempotencyKey string    `gorm:"column:idempotency_key;size:128;not null;uniqueIndex:idx_fund_freezes_idempotency_key"`
	UserID         int64     `gorm:"column:user_id;not null;index:idx_fund_freezes_user_id"`
	OrderID        int64     `gorm:"column:order_id;not null;index:idx_fund_freezes_order_id"`
	Symbol         string    `gorm:"column:symbol;size:32;not null"`
	Asset          string    `gorm:"column:asset;size:32;not null"`
	Amount         string    `gorm:"column:amount;type:text;not null"`
	Reason         string    `gorm:"column:reason;size:32;not null"`
	Status         string    `gorm:"column:status;size:32;not null;index:idx_fund_freezes_status"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
	UpdatedAt      time.Time `gorm:"column:updated_at;not null"`
}

func (FundFreeze) TableName() string {
	return "fund_freezes"
}
