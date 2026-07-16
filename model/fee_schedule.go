package model

import "time"

type FeeSchedule struct {
	ID             uint      `gorm:"primaryKey;column:id"`
	Symbol         string    `gorm:"column:symbol;size:32;not null;index:idx_fee_schedules_lookup,priority:1"`
	UserTier       string    `gorm:"column:user_tier;size:32;not null;index:idx_fee_schedules_lookup,priority:2"`
	Role           string    `gorm:"column:role;size:16;not null;index:idx_fee_schedules_lookup,priority:3"`
	FeeAssetMode   string    `gorm:"column:fee_asset_mode;size:16;not null"`
	FeeAsset       string    `gorm:"column:fee_asset;size:32;not null"`
	RateBps        int64     `gorm:"column:rate_bps;not null"`
	MinFee         string    `gorm:"column:min_fee;type:text;not null"`
	FeePrecision   string    `gorm:"column:fee_precision;type:text;not null"`
	RebateBps      int64     `gorm:"column:rebate_bps;not null;default:0"`
	StartsAtMillis int64     `gorm:"column:starts_at_millis;not null;default:0"`
	EndsAtMillis   int64     `gorm:"column:ends_at_millis;not null;default:0"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
	UpdatedAt      time.Time `gorm:"column:updated_at;not null"`
}

func (FeeSchedule) TableName() string {
	return "fee_schedules"
}
