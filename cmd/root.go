package cmd

import (
	"context"
	"fmt"
	"os"
	"syscall"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/summer/quick_match/config"
	"github.com/summer/quick_match/internal/runtimekit"
	applog "github.com/summer/quick_match/log"
)

type appContext struct {
	configFile string
	logLevel   string
	config     config.Config
	logger     *zap.Logger
}

func NewRootCommand() *cobra.Command {
	app := &appContext{}

	root := &cobra.Command{
		Use:           "quick_match",
		Short:         "quick_match trading match system",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			return app.init()
		},
	}

	root.PersistentFlags().StringVar(&app.configFile, "config", "", "config file path")
	root.PersistentFlags().StringVar(&app.logLevel, "log-level", "info", "log level")
	root.AddCommand(newOrderCommand(app), newMatchCommand(app), newSettleCommand(app), newMigrateCommand(app))

	return root
}

func Execute() error {
	return NewRootCommand().Execute()
}

func (a *appContext) init() error {
	loaded, err := config.Load(a.configFile, a.logLevel)
	if err != nil {
		return err
	}
	logger, err := applog.New(loaded.LogLevel)
	if err != nil {
		return err
	}

	a.config = loaded
	a.logger = logger
	return nil
}

func (a *appContext) runService(_ *cobra.Command, service string, run func(context.Context) error) error {
	var runErr error
	runtimekit.Recover(func() {
		ctx, cancel := runtimekit.SignalContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		runErr = run(ctx)
	}, func(report runtimekit.PanicReport) {
		runErr = fmt.Errorf("panic in %s: %v", service, report.Value)
		if a.logger != nil {
			a.logger.Error("panic recovered",
				zap.String(runtimekit.FieldService, service),
				zap.Any("panic", report.Value),
				zap.ByteString("stack", report.Stack),
			)
		}
	})

	if a.logger != nil {
		_ = a.logger.Sync()
	}

	return runErr
}
