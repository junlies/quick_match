package model

import "time"

type OrderBookSnapshot struct {
	ID        uint      `gorm:"primaryKey;column:id"`
	Symbol    string    `gorm:"column:symbol;size:32;not null;index:idx_order_book_snapshots_symbol_sequence,priority:1"`
	Sequence  int64     `gorm:"column:sequence;not null;index:idx_order_book_snapshots_symbol_sequence,priority:2"`
	Checksum  string    `gorm:"column:checksum;size:64;not null"`
	Payload   string    `gorm:"column:payload;type:text;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

func (OrderBookSnapshot) TableName() string {
	return "order_book_snapshots"
}
