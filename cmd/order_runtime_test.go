package cmd

import (
	"errors"
	"testing"

	"github.com/summer/quick_match/internal/dbconn"
)

func TestBuildOrderRuntimeRejectsMissingKafkaBrokers(t *testing.T) {
	_, cleanup, err := buildOrderRuntime(orderRuntimeConfig{
		DBDriver:        dbconn.DriverSQLite,
		DBDSN:           ":memory:",
		SnowflakeNodeID: 1,
	})
	if cleanup != nil {
		cleanup()
	}
	if !errors.Is(err, errOrderRuntimeConfig) {
		t.Fatalf("buildOrderRuntime() error = %v, want errOrderRuntimeConfig", err)
	}
}

func TestBuildOrderRuntime(t *testing.T) {
	runtime, cleanup, err := buildOrderRuntime(orderRuntimeConfig{
		KafkaBrokers:    []string{"127.0.0.1:9092"},
		DBDriver:        dbconn.DriverSQLite,
		DBDSN:           ":memory:",
		SnowflakeNodeID: 1,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("buildOrderRuntime() error = %v", err)
	}
	if runtime.server == nil || runtime.submitter == nil {
		t.Fatalf("runtime = %+v, want server and submitter", runtime)
	}
}
