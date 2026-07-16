package model

import "time"

type FeeRecord struct {
	ID           uint      `gorm:"primaryKey;column:id"`
	DealID       int64     `gorm:"column:deal_id;not null;uniqueIndex:idx_fee_records_deal_order_role,priority:1"`
	OrderID      int64     `gorm:"column:order_id;not null;uniqueIndex:idx_fee_records_deal_order_role,priority:2;index:idx_fee_records_order_id"`
	UserID       int64     `gorm:"column:user_id;not null;index:idx_fee_records_user_id"`
	Symbol       string    `gorm:"column:symbol;size:32;not null;index:idx_fee_records_symbol"`
	Role         string    `gorm:"column:role;size:16;not null;uniqueIndex:idx_fee_records_deal_order_role,priority:3"`
	UserTier     string    `gorm:"column:user_tier;size:32;not null"`
	Asset        string    `gorm:"column:asset;size:32;not null"`
	Amount       string    `gorm:"column:amount;type:text;not null"`
	RebateAmount string    `gorm:"column:rebate_amount;type:text;not null"`
	CreatedAt    time.Time `gorm:"column:created_at;not null"`
}

func (FeeRecord) TableName() string {
	return "fee_records"
}
