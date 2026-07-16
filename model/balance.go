package model

import "time"

type Balance struct {
	ID        uint      `gorm:"primaryKey;column:id"`
	UserID    int64     `gorm:"column:user_id;not null;uniqueIndex:idx_balances_user_asset"`
	Asset     string    `gorm:"column:asset;size:32;not null;uniqueIndex:idx_balances_user_asset"`
	Available string    `gorm:"column:available;type:text;not null"`
	Frozen    string    `gorm:"column:frozen;type:text;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

func (Balance) TableName() string {
	return "balances"
}
