package model

import "time"

type ProcessedSettlement struct {
	DealID    int64     `gorm:"primaryKey;column:deal_id"`
	Symbol    string    `gorm:"column:symbol;size:32;not null;index:idx_processed_settlements_symbol"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

func (ProcessedSettlement) TableName() string {
	return "processed_settlements"
}
