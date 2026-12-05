package main

import (
	"beanstack/api/clienterror"
	"beanstack/internal/beanstack/cli"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	urfave "github.com/urfave/cli/v3"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func main() {
	ctx := context.Background()

	productionLogging := os.Getenv("BEANSTACK_CLI_DEBUG") != "true"

	var logOptions []logging.Option

	if productionLogging {
		logOptions = append(logOptions, func(cfg *zap.Config) {
			cfg.Level = zap.NewAtomicLevelAt(zap.ErrorLevel)
			cfg.EncoderConfig.StacktraceKey = ""
		})
	}

	logOptions = append(logOptions, func(cfg *zap.Config) {
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		cfg.EncoderConfig.CallerKey = ""
		cfg.EncoderConfig.TimeKey = ""
	})

	logging.Init(false, logOptions...)

	app := cli.NewApp()

	err := app.Run(ctx, os.Args)
	if err != nil {
		violations := clienterror.FieldViolations(err)
		if len(violations) == 0 {
			logging.FromContext(ctx).Error(err)
		} else {
			logging.FromContext(ctx).Error(fmt.Errorf("%w:\n  - %s", err, strings.Join(violations, "\n  - ")))
		}
	}

	var usageError cliError.UsageError
	if errors.As(err, &usageError) {
		err := urfave.ShowSubcommandHelp(usageError.Command())
		if err != nil {
			logging.FromContext(ctx).Panic(fmt.Errorf("failed to show subcommand help: %w", err))
		}
	}

	if err != nil {
		os.Exit(1)
	}
}
