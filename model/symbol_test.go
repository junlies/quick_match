package model

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	symbolrules "github.com/summer/quick_match/internal/symbol"
	"gorm.io/gorm/schema"
)

func TestSymbolSchema(t *testing.T) {
	parsed, err := schema.Parse(&Symbol{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("schema.Parse() error = %v", err)
	}

	if parsed.Table != "symbols" {
		t.Fatalf("table = %q, want symbols", parsed.Table)
	}

	fields := map[string]string{
		"Code":           "code",
		"BaseAsset":      "base_asset",
		"QuoteAsset":     "quote_asset",
		"PriceScale":     "price_scale",
		"QtyScale":       "qty_scale",
		"TickSize":       "tick_size",
		"LotSize":        "lot_size",
		"PriceLimitLow":  "price_limit_low",
		"PriceLimitHigh": "price_limit_high",
		"MinNotional":    "min_notional",
		"MaxNotional":    "max_notional",
		"MinOrderQty":    "min_order_qty",
		"MaxOrderQty":    "max_order_qty",
		"Status":         "status",
	}

	for fieldName, dbName := range fields {
		field := parsed.FieldsByName[fieldName]
		if field == nil {
			t.Fatalf("field %s not found", fieldName)
		}
		if field.DBName != dbName {
			t.Fatalf("field %s DBName = %q, want %q", fieldName, field.DBName, dbName)
		}
	}

	code := parsed.FieldsByName["Code"]
	if _, ok := code.TagSettings["UNIQUEINDEX"]; !ok {
		t.Fatalf("Code tag settings = %#v, want UNIQUEINDEX", code.TagSettings)
	}
}

func TestSymbolModelDoesNotUseSoftDelete(t *testing.T) {
	if _, ok := reflect.TypeOf(Symbol{}).FieldByName("DeletedAt"); ok {
		t.Fatal("Symbol must not include DeletedAt; delist through status")
	}
}

func TestSymbolToRule(t *testing.T) {
	model := Symbol{
		Code:           "BTC-USDT",
		BaseAsset:      "BTC",
		QuoteAsset:     "USDT",
		PriceScale:     2,
		QtyScale:       8,
		TickSize:       5,
		LotSize:        10,
		PriceLimitLow:  6000000,
		PriceLimitHigh: 7000000,
		MinNotional:    1000,
		MaxNotional:    1000000,
		MinOrderQty:    10,
		MaxOrderQty:    100000,
		Status:         string(symbolrules.StatusTrading),
	}

	rule, err := model.ToRule()
	if err != nil {
		t.Fatalf("ToRule() error = %v", err)
	}

	if rule.Code != model.Code ||
		rule.BaseAsset != model.BaseAsset ||
		rule.QuoteAsset != model.QuoteAsset ||
		rule.PriceScale != model.PriceScale ||
		rule.QtyScale != model.QtyScale ||
		rule.TickSize != model.TickSize ||
		rule.LotSize != model.LotSize ||
		rule.PriceLimitLow != model.PriceLimitLow ||
		rule.PriceLimitHigh != model.PriceLimitHigh ||
		rule.MinNotional != model.MinNotional ||
		rule.MaxNotional != model.MaxNotional ||
		rule.MinOrderQty != model.MinOrderQty ||
		rule.MaxOrderQty != model.MaxOrderQty ||
		rule.Status != symbolrules.StatusTrading {
		t.Fatalf("rule = %+v, model = %+v", rule, model)
	}
}

func TestSymbolToRuleRejectsInvalidModel(t *testing.T) {
	_, err := Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   0,
		LotSize:    10,
		Status:     string(symbolrules.StatusTrading),
	}.ToRule()
	if !errors.Is(err, symbolrules.ErrInvalidSymbol) {
		t.Fatalf("ToRule() error = %v, want ErrInvalidSymbol", err)
	}
}

func TestNewSymbolFromRule(t *testing.T) {
	rule := symbolrules.Symbol{
		Code:           "ETH-USDT",
		BaseAsset:      "ETH",
		QuoteAsset:     "USDT",
		PriceScale:     2,
		QtyScale:       8,
		TickSize:       1,
		LotSize:        1,
		PriceLimitLow:  10,
		PriceLimitHigh: 1000000,
		MinNotional:    100,
		MaxNotional:    100000,
		MinOrderQty:    1,
		MaxOrderQty:    1000,
		Status:         symbolrules.StatusPaused,
	}

	model, err := NewSymbolFromRule(rule)
	if err != nil {
		t.Fatalf("NewSymbolFromRule() error = %v", err)
	}

	if model.Code != rule.Code ||
		model.BaseAsset != rule.BaseAsset ||
		model.QuoteAsset != rule.QuoteAsset ||
		model.PriceScale != rule.PriceScale ||
		model.QtyScale != rule.QtyScale ||
		model.TickSize != rule.TickSize ||
		model.LotSize != rule.LotSize ||
		model.PriceLimitLow != rule.PriceLimitLow ||
		model.PriceLimitHigh != rule.PriceLimitHigh ||
		model.MinNotional != rule.MinNotional ||
		model.MaxNotional != rule.MaxNotional ||
		model.MinOrderQty != rule.MinOrderQty ||
		model.MaxOrderQty != rule.MaxOrderQty ||
		model.Status != string(rule.Status) {
		t.Fatalf("model = %+v, rule = %+v", model, rule)
	}
}

func TestNewSymbolFromRuleRejectsInvalidRule(t *testing.T) {
	_, err := NewSymbolFromRule(symbolrules.Symbol{
		Code:       "",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   1,
		LotSize:    1,
		Status:     symbolrules.StatusTrading,
	})
	if !errors.Is(err, symbolrules.ErrInvalidSymbol) {
		t.Fatalf("NewSymbolFromRule() error = %v, want ErrInvalidSymbol", err)
	}
}
