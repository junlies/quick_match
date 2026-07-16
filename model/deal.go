package model

import "time"

type Deal struct {
	ID           int64     `gorm:"primaryKey;column:id"`
	Sequence     int64     `gorm:"column:sequence;not null;index:idx_deals_symbol_sequence,priority:2"`
	Symbol       string    `gorm:"column:symbol;size:32;not null;index:idx_deals_symbol_created_at,priority:1;index:idx_deals_symbol_sequence,priority:1"`
	TakerOrderID int64     `gorm:"column:taker_order_id;not null;index:idx_deals_taker_order_id"`
	MakerOrderID int64     `gorm:"column:maker_order_id;not null;index:idx_deals_maker_order_id"`
	TakerRole    string    `gorm:"column:taker_role;size:16;not null;default:'TAKER'"`
	MakerRole    string    `gorm:"column:maker_role;size:16;not null;default:'MAKER'"`
	Price        int64     `gorm:"column:price;not null"`
	Quantity     int64     `gorm:"column:quantity;not null"`
	QuoteAmount  string    `gorm:"column:quote_amount;size:80;not null"`
	CreatedAt    time.Time `gorm:"column:created_at;not null;index:idx_deals_symbol_created_at,priority:2"`
}

func (Deal) TableName() string {
	return "deals"
}
