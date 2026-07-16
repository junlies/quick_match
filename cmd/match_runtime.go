package cmd

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/summer/quick_match/internal/checkpoint"
	"github.com/summer/quick_match/internal/dbconn"
	"github.com/summer/quick_match/internal/deadletter"
	"github.com/summer/quick_match/internal/kafkamq"
	"github.com/summer/quick_match/internal/leader"
	"github.com/summer/quick_match/internal/matchcore"
	"github.com/summer/quick_match/internal/matchoutbox"
	"github.com/summer/quick_match/internal/matchrecover"
	"github.com/summer/quick_match/internal/matchservice"
	"github.com/summer/quick_match/internal/matchsnapshot"
	"github.com/summer/quick_match/internal/messaging"
	"github.com/summer/quick_match/internal/snowflake"
	"github.com/summer/quick_match/internal/symbolstore"
	"github.com/summer/quick_match/model"
)

var errMatchRuntimeConfig = errors.New("invalid match runtime config")

type matchRuntimeConfig struct {
	Symbol          string
	KafkaBrokers    []string
	DBDriver        string
	DBDSN           string
	SnowflakeNodeID int64
}

type matchRuntime struct {
	worker *matchservice.Worker
}

func buildMatchRuntime(config matchRuntimeConfig) (*matchRuntime, func(), error) {
	if config.Symbol == "" {
		return nil, nil, fmt.Errorf("%w: symbol is required", errMatchRuntimeConfig)
	}
	if len(config.KafkaBrokers) == 0 {
		return nil, nil, fmt.Errorf("%w: kafka brokers are required", errMatchRuntimeConfig)
	}
	if config.DBDriver == "" {
		config.DBDriver = dbconn.DriverPostgres
	}
	if config.SnowflakeNodeID == 0 {
		config.SnowflakeNodeID = 1
	}

	db, err := dbconn.Open(dbconn.Config{Driver: config.DBDriver, DSN: config.DBDSN})
	if err != nil {
		return nil, nil, err
	}
	if err := model.AutoMigrate(db); err != nil {
		return nil, nil, err
	}
	if _, err := leader.NewStore(db).Acquire(context.Background(), config.Symbol, fmt.Sprintf("match-node-%d", config.SnowflakeNodeID), 30*time.Second); err != nil {
		return nil, nil, err
	}

	rule, err := symbolstore.NewProvider(db).GetSymbol(context.Background(), config.Symbol)
	if err != nil {
		return nil, nil, err
	}
	spec := matchcore.SymbolSpec{
		Symbol:     rule.Code,
		BaseAsset:  rule.BaseAsset,
		QuoteAsset: rule.QuoteAsset,
		PriceScale: int64(rule.PriceScale),
		QtyScale:   int64(rule.QtyScale),
		TickSize:   rule.TickSize,
		LotSize:    rule.LotSize,
		Status:     matchcore.SymbolStatus(rule.Status),
	}
	snapshotStore := matchsnapshot.NewStore(db)
	engine, err := matchrecover.RecoverWithSnapshot(context.Background(), db, spec, snapshotStore, nil)
	if err != nil {
		return nil, nil, err
	}
	latestSequence, err := matchrecover.RecoverLatestSequence(context.Background(), db, config.Symbol)
	if err != nil {
		return nil, nil, err
	}
	engine.SetSequence(latestSequence)

	generator, err := snowflake.NewGenerator(config.SnowflakeNodeID)
	if err != nil {
		return nil, nil, err
	}
	processor, err := matchservice.NewProcessor(config.Symbol, engine, generator)
	if err != nil {
		return nil, nil, err
	}

	consumer, err := kafkamq.NewConsumer(config.KafkaBrokers, messaging.TopicOrders, "quick_match.match."+config.Symbol)
	if err != nil {
		return nil, nil, err
	}
	producer, err := kafkamq.NewProducer(config.KafkaBrokers)
	if err != nil {
		_ = consumer.Close()
		return nil, nil, err
	}
	outbox := matchoutbox.NewStore(db)
	checkpointStore := checkpoint.NewStore(db)
	deadLetterStore := deadletter.NewStore(db)
	worker := matchservice.NewWorker(consumer, processor, outbox, producer, matchservice.WithSnapshotSaver(snapshotStore, 10000), matchservice.WithCheckpointStore(checkpointStore), matchservice.WithDeadLetterSink(deadLetterStore))
	cleanup := func() {
		_ = consumer.Close()
		_ = producer.Close()
	}

	return &matchRuntime{worker: worker}, cleanup, nil
}
