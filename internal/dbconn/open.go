package dbconn

import (
	"errors"
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const (
	DriverSQLite   = "sqlite"
	DriverPostgres = "postgres"
)

var ErrInvalidConfig = errors.New("invalid database config")

type Config struct {
	Driver string
	DSN    string
}

func Open(config Config) (*gorm.DB, error) {
	if config.DSN == "" {
		return nil, fmt.Errorf("%w: dsn is required", ErrInvalidConfig)
	}

	switch config.Driver {
	case DriverSQLite:
		return gorm.Open(sqlite.Open(config.DSN), &gorm.Config{})
	case DriverPostgres:
		return gorm.Open(postgres.Open(config.DSN), &gorm.Config{})
	default:
		return nil, fmt.Errorf("%w: unsupported driver %q", ErrInvalidConfig, config.Driver)
	}
}
