package cmd

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/summer/quick_match/internal/dbconn"
	symbolrules "github.com/summer/quick_match/internal/symbol"
	"github.com/summer/quick_match/model"
)

func TestBuildMatchRuntimeRejectsMissingKafkaBrokers(t *testing.T) {
	_, cleanup, err := buildMatchRuntime(matchRuntimeConfig{
		Symbol:          "BTC-USDT",
		DBDriver:        dbconn.DriverSQLite,
		DBDSN:           ":memory:",
		SnowflakeNodeID: 1,
	})
	if cleanup != nil {
		cleanup()
	}
	if !errors.Is(err, errMatchRuntimeConfig) {
		t.Fatalf("buildMatchRuntime() error = %v, want errMatchRuntimeConfig", err)
	}
}

func TestBuildMatchRuntime(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "match.db")
	seedSymbolDB(t, dbPath)

	runtime, cleanup, err := buildMatchRuntime(matchRuntimeConfig{
		Symbol:          "BTC-USDT",
		KafkaBrokers:    []string{"127.0.0.1:9092"},
		DBDriver:        dbconn.DriverSQLite,
		DBDSN:           dbPath,
		SnowflakeNodeID: 1,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("buildMatchRuntime() error = %v", err)
	}
	if runtime.worker == nil {
		t.Fatalf("runtime = %+v, want worker", runtime)
	}
}

func seedSymbolDB(t *testing.T, dbPath string) {
	t.Helper()

	db, err := dbconn.Open(dbconn.Config{Driver: dbconn.DriverSQLite, DSN: dbPath})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	saved, err := model.NewSymbolFromRule(symbolrules.Symbol{
		Code:       "BTC-USDT",
		BaseAsset:  "BTC",
		QuoteAsset: "USDT",
		PriceScale: 2,
		QtyScale:   8,
		TickSize:   1,
		LotSize:    1,
		Status:     symbolrules.StatusTrading,
	})
	if err != nil {
		t.Fatalf("NewSymbolFromRule() error = %v", err)
	}
	saved.CreatedAt = time.Unix(1, 0)
	saved.UpdatedAt = time.Unix(1, 0)
	if err := db.Create(&saved).Error; err != nil {
		t.Fatalf("Create() error = %v", err)
	}
}
