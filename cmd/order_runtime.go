package cmd

import (
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	orderv1 "github.com/summer/quick_match/api/order/v1"
	"github.com/summer/quick_match/internal/dbconn"
	"github.com/summer/quick_match/internal/kafkamq"
	"github.com/summer/quick_match/internal/order"
	"github.com/summer/quick_match/internal/orderfunds"
	"github.com/summer/quick_match/internal/ordergrpc"
	"github.com/summer/quick_match/internal/orderidempotency"
	"github.com/summer/quick_match/internal/ratelimit"
	"github.com/summer/quick_match/internal/snowflake"
	"github.com/summer/quick_match/internal/symbolstore"
	"github.com/summer/quick_match/model"
	"google.golang.org/grpc"
)

var errOrderRuntimeConfig = errors.New("invalid order runtime config")

type orderRuntimeConfig struct {
	KafkaBrokers    []string
	DBDriver        string
	DBDSN           string
	SnowflakeNodeID int64
	RedisAddr       string
	RateLimitKey    string
	RateLimitTPS    int64
}

type orderRuntime struct {
	server    *grpc.Server
	submitter *order.Submitter
}

func buildOrderRuntime(config orderRuntimeConfig) (*orderRuntime, func(), error) {
	if len(config.KafkaBrokers) == 0 {
		return nil, nil, fmt.Errorf("%w: kafka brokers are required", errOrderRuntimeConfig)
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

	producer, err := kafkamq.NewProducer(config.KafkaBrokers)
	if err != nil {
		return nil, nil, err
	}
	generator, err := snowflake.NewGenerator(config.SnowflakeNodeID)
	if err != nil {
		_ = producer.Close()
		return nil, nil, err
	}

	validator := order.NewValidator(symbolstore.NewProvider(db), order.WithIDGenerator(generator))
	options := []order.SubmitterOption{order.WithFreezer(orderfunds.NewStore(db)), order.WithIdempotencyStore(orderidempotency.NewStore(db))}
	var redisClient *redis.Client
	if config.RateLimitTPS > 0 {
		if config.RedisAddr == "" {
			_ = producer.Close()
			return nil, nil, fmt.Errorf("%w: redis addr is required when rate limit is enabled", errOrderRuntimeConfig)
		}
		if config.RateLimitKey == "" {
			config.RateLimitKey = "quick_match:order:tps"
		}
		redisClient = redis.NewClient(&redis.Options{Addr: config.RedisAddr})
		limiter, err := ratelimit.NewRedisFixedWindowLimiter(redisClient, ratelimit.RedisFixedWindowConfig{
			Key:    config.RateLimitKey,
			Limit:  config.RateLimitTPS,
			Window: time.Second,
		})
		if err != nil {
			_ = redisClient.Close()
			_ = producer.Close()
			return nil, nil, err
		}
		options = append(options, order.WithLimiter(limiter))
	}
	submitter := order.NewSubmitter(validator, producer, options...)
	server := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(server, ordergrpc.NewServer(submitter))

	cleanup := func() {
		server.Stop()
		if redisClient != nil {
			_ = redisClient.Close()
		}
		_ = producer.Close()
	}

	return &orderRuntime{server: server, submitter: submitter}, cleanup, nil
}
