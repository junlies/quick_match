package symbolstore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/order"
	symbolrules "github.com/summer/quick_match/internal/symbol"
	"github.com/summer/quick_match/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestProviderGetSymbol(t *testing.T) {
	db := openTestDB(t)
	if err := db.Create(&model.Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   5,
		LotSize:    10,
		Status:     string(symbolrules.StatusTrading),
		CreatedAt:  time.Unix(1, 0),
		UpdatedAt:  time.Unix(1, 0),
	}).Error; err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	rule, err := NewProvider(db).GetSymbol(context.Background(), "BTC-USDT")
	if err != nil {
		t.Fatalf("GetSymbol() error = %v", err)
	}
	if rule.Code != "BTC-USDT" || rule.TickSize != 5 || rule.LotSize != 10 {
		t.Fatalf("rule = %+v", rule)
	}
}

func TestProviderGetSymbolNotFound(t *testing.T) {
	_, err := NewProvider(openTestDB(t)).GetSymbol(context.Background(), "BTC-USDT")
	if !errors.Is(err, order.ErrSymbolUnavailable) {
		t.Fatalf("GetSymbol() error = %v, want ErrSymbolUnavailable", err)
	}
}

func TestProviderRejectsNilDB(t *testing.T) {
	_, err := NewProvider(nil).GetSymbol(context.Background(), "BTC-USDT")
	if !errors.Is(err, model.ErrNilDB) {
		t.Fatalf("GetSymbol() error = %v, want model.ErrNilDB", err)
	}
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	return db
}
