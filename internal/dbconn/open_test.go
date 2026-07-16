package dbconn

import (
	"errors"
	"testing"

	"github.com/summer/quick_match/model"
)

func TestOpenSQLite(t *testing.T) {
	db, err := Open(Config{Driver: DriverSQLite, DSN: ":memory:"})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	if err := model.AutoMigrate(db); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
}

func TestOpenRejectsInvalidConfig(t *testing.T) {
	tests := []Config{
		{Driver: "", DSN: ":memory:"},
		{Driver: DriverSQLite, DSN: ""},
		{Driver: DriverPostgres, DSN: ""},
		{Driver: "mysql", DSN: "dsn"},
	}
	for _, tt := range tests {
		if _, err := Open(tt); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("Open(%+v) error = %v, want ErrInvalidConfig", tt, err)
		}
	}
}
