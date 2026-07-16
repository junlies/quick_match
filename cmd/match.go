package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/summer/quick_match/internal/dbconn"
	"github.com/summer/quick_match/internal/runtimekit"
)

func newMatchCommand(app *appContext) *cobra.Command {
	var symbol string
	var kafkaBrokers string
	var dbDriver string
	var dbDSN string
	var snowflakeNodeID int64
	command := &cobra.Command{
		Use:   "match",
		Short: "start match service for one symbol",
		RunE: func(cmd *cobra.Command, args []string) error {
			if symbol == "" {
				return fmt.Errorf("--symbol is required")
			}
			return app.runService(cmd, "match", func(ctx context.Context) error {
				if kafkaBrokers != "" {
					runtime, cleanup, err := buildMatchRuntime(matchRuntimeConfig{
						Symbol:          symbol,
						KafkaBrokers:    splitCSV(kafkaBrokers),
						DBDriver:        dbDriver,
						DBDSN:           dbDSN,
						SnowflakeNodeID: snowflakeNodeID,
					})
					if cleanup != nil {
						defer cleanup()
					}
					if err != nil {
						return err
					}
					if app.logger != nil {
						app.logger.Info("match worker started",
							zap.String(runtimekit.FieldService, "match"),
							zap.String(runtimekit.FieldSymbol, symbol),
						)
					}
					return runtime.worker.Run(ctx)
				}

				if app.logger != nil {
					app.logger.Info("match service skeleton started",
						zap.String(runtimekit.FieldService, "match"),
						zap.String(runtimekit.FieldSymbol, symbol),
					)
				}
				return nil
			})
		},
	}
	command.Flags().StringVar(&symbol, "symbol", "", "symbol to match")
	command.Flags().StringVar(&kafkaBrokers, "kafka-brokers", "", "comma separated Kafka brokers")
	command.Flags().StringVar(&dbDriver, "db-driver", dbconn.DriverPostgres, "database driver: postgres or sqlite")
	command.Flags().StringVar(&dbDSN, "db-dsn", "", "database DSN")
	command.Flags().Int64Var(&snowflakeNodeID, "snowflake-node-id", 1, "snowflake node id")
	return command
}
