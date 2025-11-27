package main

import (
	"beanstack/internal/agent/api"
	"beanstack/internal/agent/args"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/setup"
	"beanstack/internal/utils/clock"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/The127/ioc"
	"github.com/avast/retry-go"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack agent")

	err := config.Init()
	if err != nil {
		panic(fmt.Errorf("failed to initialize config: %w", err))
	}

	dc := ioc.NewDependencyCollection()

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) clock.Service {
		return clock.NewClockService()
	})

	dbConnection, err := setup.Database(dc, config.C.Db)
	if err != nil {
		panic(fmt.Errorf("failed to setup database: %w", err))
	}

	err = retry.Do(
		func() error {
			return dbConnection.Migrate(ctx)
		},
		retry.Attempts(5),
		retry.Delay(time.Second*5),
		retry.DelayType(retry.FixedDelay),
		retry.OnRetry(func(n uint, err error) {
			logging.Logger.Warnf("failed to migrate database: %s, retrying in 5 seconds", err)
		}),
	)
	if err != nil {
		logging.Logger.Panicf("failed to migrate database: %s", err)
	}

	dp := dc.BuildProvider()

	err = api.StartGrpc(ctx, dp, "0.0.0.0", 4545)
	if err != nil {
		panic(err)
	}

	waitForShutdown(cancel)
}

func waitForShutdown(cancel context.CancelFunc) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL)

	<-sigs
	cancel()

	// wait for a graceful shutdown
	time.Sleep(1 * time.Second)
}
