package model

import (
	"time"

	symbolrules "github.com/summer/quick_match/internal/symbol"
)

type Symbol struct {
	ID             uint      `gorm:"primaryKey;column:id"`
	Code           string    `gorm:"column:code;size:32;not null;uniqueIndex:idx_symbols_code"`
	BaseAsset      string    `gorm:"column:base_asset;size:32;not null"`
	QuoteAsset     string    `gorm:"column:quote_asset;size:32;not null"`
	PriceScale     int32     `gorm:"column:price_scale;not null"`
	QtyScale       int32     `gorm:"column:qty_scale;not null"`
	TickSize       int64     `gorm:"column:tick_size;not null"`
	LotSize        int64     `gorm:"column:lot_size;not null"`
	PriceLimitLow  int64     `gorm:"column:price_limit_low;not null;default:0"`
	PriceLimitHigh int64     `gorm:"column:price_limit_high;not null;default:0"`
	MinNotional    int64     `gorm:"column:min_notional;not null;default:0"`
	MaxNotional    int64     `gorm:"column:max_notional;not null;default:0"`
	MinOrderQty    int64     `gorm:"column:min_order_qty;not null;default:0"`
	MaxOrderQty    int64     `gorm:"column:max_order_qty;not null;default:0"`
	Status         string    `gorm:"column:status;size:16;not null"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
	UpdatedAt      time.Time `gorm:"column:updated_at;not null"`
}

func (Symbol) TableName() string {
	return "symbols"
}

func (m Symbol) ToRule() (symbolrules.Symbol, error) {
	rule := symbolrules.Symbol{
		Code:           m.Code,
		BaseAsset:      m.BaseAsset,
		QuoteAsset:     m.QuoteAsset,
		PriceScale:     m.PriceScale,
		QtyScale:       m.QtyScale,
		TickSize:       m.TickSize,
		LotSize:        m.LotSize,
		PriceLimitLow:  m.PriceLimitLow,
		PriceLimitHigh: m.PriceLimitHigh,
		MinNotional:    m.MinNotional,
		MaxNotional:    m.MaxNotional,
		MinOrderQty:    m.MinOrderQty,
		MaxOrderQty:    m.MaxOrderQty,
		Status:         symbolrules.Status(m.Status),
	}
	if err := rule.Validate(); err != nil {
		return symbolrules.Symbol{}, err
	}

	return rule, nil
}

func NewSymbolFromRule(rule symbolrules.Symbol) (Symbol, error) {
	if err := rule.Validate(); err != nil {
		return Symbol{}, err
	}

	return Symbol{
		Code:           rule.Code,
		BaseAsset:      rule.BaseAsset,
		QuoteAsset:     rule.QuoteAsset,
		PriceScale:     rule.PriceScale,
		QtyScale:       rule.QtyScale,
		TickSize:       rule.TickSize,
		LotSize:        rule.LotSize,
		PriceLimitLow:  rule.PriceLimitLow,
		PriceLimitHigh: rule.PriceLimitHigh,
		MinNotional:    rule.MinNotional,
		MaxNotional:    rule.MaxNotional,
		MinOrderQty:    rule.MinOrderQty,
		MaxOrderQty:    rule.MaxOrderQty,
		Status:         string(rule.Status),
	}, nil
}
