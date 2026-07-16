package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/summer/quick_match/internal/dbconn"
	"github.com/summer/quick_match/internal/kafkamq"
	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/orderstore"
	"github.com/summer/quick_match/internal/settlepersist"
	"github.com/summer/quick_match/internal/settleservice"
	"github.com/summer/quick_match/internal/symbolstore"
	"github.com/summer/quick_match/model"
)

var errSettleRuntimeConfig = errors.New("invalid settle runtime config")

type settleRuntimeConfig struct {
	Symbol       string
	KafkaBrokers []string
	DBDriver     string
	DBDSN        string
}

type settleRuntime struct {
	worker *settleservice.Worker
}

func buildSettleRuntime(config settleRuntimeConfig) (*settleRuntime, func(), error) {
	if config.Symbol == "" {
		return nil, nil, fmt.Errorf("%w: symbol is required", errSettleRuntimeConfig)
	}
	if len(config.KafkaBrokers) == 0 {
		return nil, nil, fmt.Errorf("%w: kafka brokers are required", errSettleRuntimeConfig)
	}
	if config.DBDriver == "" {
		config.DBDriver = dbconn.DriverPostgres
	}

	db, err := dbconn.Open(dbconn.Config{Driver: config.DBDriver, DSN: config.DBDSN})
	if err != nil {
		return nil, nil, err
	}
	if err := model.AutoMigrate(db); err != nil {
		return nil, nil, err
	}

	processor, err := settleservice.NewProcessorFromProvider(context.Background(), config.Symbol, symbolstore.NewProvider(db))
	if err != nil {
		return nil, nil, err
	}
	consumer, err := kafkamq.NewConsumer(config.KafkaBrokers, messaging.TopicMatchResults, "quick_match.settle."+config.Symbol)
	if err != nil {
		return nil, nil, err
	}
	applier := settlepersist.NewStore(db, orderstore.NewOwnerProvider(db))
	worker := settleservice.NewWorker(consumer, processor, applier)
	cleanup := func() {
		_ = consumer.Close()
	}

	return &settleRuntime{worker: worker}, cleanup, nil
}
