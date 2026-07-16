package cmd

import (
	"context"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/summer/quick_match/internal/dbconn"
	"github.com/summer/quick_match/internal/runtimekit"
	"github.com/summer/quick_match/model"
)

func newMigrateCommand(app *appContext) *cobra.Command {
	var dbDriver string
	var dbDSN string
	command := &cobra.Command{
		Use:   "migrate",
		Short: "run database migrations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.runService(cmd, "migrate", func(ctx context.Context) error {
				db, err := dbconn.Open(dbconn.Config{Driver: dbDriver, DSN: dbDSN})
				if err != nil {
					return err
				}
				if err := model.AutoMigrate(db.WithContext(ctx)); err != nil {
					return err
				}
				if app.logger != nil {
					app.logger.Info("database migrations completed", zap.String(runtimekit.FieldService, "migrate"))
				}
				return nil
			})
		},
	}
	command.Flags().StringVar(&dbDriver, "db-driver", dbconn.DriverPostgres, "database driver: postgres or sqlite")
	command.Flags().StringVar(&dbDSN, "db-dsn", "", "database DSN")
	return command
}
