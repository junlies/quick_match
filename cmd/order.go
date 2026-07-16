package cmd

import (
	"context"
	"net"
	"strings"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/summer/quick_match/internal/dbconn"
	"github.com/summer/quick_match/internal/runtimekit"
)

func newOrderCommand(app *appContext) *cobra.Command {
	var grpcAddr string
	var kafkaBrokers string
	var dbDriver string
	var dbDSN string
	var snowflakeNodeID int64
	var redisAddr string
	var rateLimitKey string
	var rateLimitTPS int64

	command := &cobra.Command{
		Use:   "order",
		Short: "start order service",
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runService(cmd, "order", func(ctx context.Context) error {
				if grpcAddr != "" {
					runtime, cleanup, err := buildOrderRuntime(orderRuntimeConfig{
						KafkaBrokers:    splitCSV(kafkaBrokers),
						DBDriver:        dbDriver,
						DBDSN:           dbDSN,
						SnowflakeNodeID: snowflakeNodeID,
						RedisAddr:       redisAddr,
						RateLimitKey:    rateLimitKey,
						RateLimitTPS:    rateLimitTPS,
					})
					if cleanup != nil {
						defer cleanup()
					}
					if err != nil {
						return err
					}

					listener, err := net.Listen("tcp", grpcAddr)
					if err != nil {
						return err
					}
					defer listener.Close()

					errCh := make(chan error, 1)
					go func() {
						errCh <- runtime.server.Serve(listener)
					}()
					if app.logger != nil {
						app.logger.Info("order grpc service started",
							zap.String(runtimekit.FieldService, "order"),
							zap.String("grpc_addr", grpcAddr),
						)
					}
					select {
					case <-ctx.Done():
						runtime.server.GracefulStop()
						return nil
					case err := <-errCh:
						return err
					}
				}

				if app.logger != nil {
					app.logger.Info("order service skeleton started", zap.String(runtimekit.FieldService, "order"))
				}
				return nil
			})
		},
	}

	command.Flags().StringVar(&grpcAddr, "grpc-addr", "", "gRPC listen address")
	command.Flags().StringVar(&kafkaBrokers, "kafka-brokers", "", "comma separated Kafka brokers")
	command.Flags().StringVar(&dbDriver, "db-driver", dbconn.DriverPostgres, "database driver: postgres or sqlite")
	command.Flags().StringVar(&dbDSN, "db-dsn", "", "database DSN")
	command.Flags().Int64Var(&snowflakeNodeID, "snowflake-node-id", 1, "snowflake node id")
	command.Flags().StringVar(&redisAddr, "redis-addr", "", "Redis address for rate limiting")
	command.Flags().StringVar(&rateLimitKey, "rate-limit-key", "quick_match:order:tps", "Redis rate limit key")
	command.Flags().Int64Var(&rateLimitTPS, "rate-limit-tps", 0, "order TPS limit; 0 disables Redis limiter")

	return command
}

func splitCSV(value string) []string {
	if value == "" {
		return nil
	}

	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}
