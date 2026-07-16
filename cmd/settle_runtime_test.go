package cmd

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/summer/quick_match/internal/dbconn"
)

func TestBuildSettleRuntimeRejectsMissingKafkaBrokers(t *testing.T) {
	_, cleanup, err := buildSettleRuntime(settleRuntimeConfig{
		Symbol:   "BTC-USDT",
		DBDriver: dbconn.DriverSQLite,
		DBDSN:    ":memory:",
	})
	if cleanup != nil {
		cleanup()
	}
	if !errors.Is(err, errSettleRuntimeConfig) {
		t.Fatalf("buildSettleRuntime() error = %v, want errSettleRuntimeConfig", err)
	}
}

func TestBuildSettleRuntime(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "settle.db")
	seedSymbolDB(t, dbPath)

	runtime, cleanup, err := buildSettleRuntime(settleRuntimeConfig{
		Symbol:       "BTC-USDT",
		KafkaBrokers: []string{"127.0.0.1:9092"},
		DBDriver:     dbconn.DriverSQLite,
		DBDSN:        dbPath,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("buildSettleRuntime() error = %v", err)
	}
	if runtime.worker == nil {
		t.Fatalf("runtime = %+v, want worker", runtime)
	}
}
