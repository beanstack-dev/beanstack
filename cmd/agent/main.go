package main

import (
	"beanstack/internal/agent/api/container"
	"beanstack/internal/agent/api/management"
	"beanstack/internal/agent/api/metadata"
	"beanstack/internal/agent/api/microvm"
	"beanstack/internal/agent/api/qemu"
	"beanstack/internal/agent/api/terminal"
	"beanstack/internal/agent/args"
	"beanstack/internal/agent/config"
	"beanstack/internal/agent/setup"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/metrics"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"time"

	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/avast/retry-go"
	"github.com/mdlayher/sdnotify"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack agent")

	sdNotifier, err := sdnotify.New()
	if err != nil {
		logging.Logger.Panicf("failed to create systemd notifier: %v", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer sdNotifier.Close()

	err = config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	dc := ioc.NewDependencyCollection()

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) clock.Service {
		return clock.NewSystemClock()
	})

	setup.Reconciler(dc, config.C)

	dbConnection, err := setup.Database(dc, config.C.Db)
	if err != nil {
		logging.Logger.Panicf("failed to setup database: %v", err)
	}

	setup.Services(dc)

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

	err = healthCheck.RunHealthServer(config.C.Monitoring.HealthSocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to start health server: %s", err)
	}

	mgmtListener, err := network.ListenerForUrl(config.C.Server.ManagementApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = management.StartGrpc(ctx, dp, mgmtListener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	metadataListener, err := network.ListenerForUrl(config.C.Server.MetadataApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = metadata.StartGrpc(ctx, dp, metadataListener)
	if err != nil {
		logging.Logger.Panicf("failed to start metadata grpc server: %s", err)
	}

	terminalListener, err := network.ListenerForUrl(config.C.Server.TerminalApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = terminal.StartGrpc(ctx, dp, terminalListener)
	if err != nil {
		logging.Logger.Panicf("failed to start terminal grpc server: %s", err)
	}

	qemuListener, err := network.ListenerForUrl(config.C.Server.QemuApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = qemu.StartGrpc(ctx, dp, qemuListener)
	if err != nil {
		logging.Logger.Panicf("failed to start qemu grpc server: %s", err)
	}

	containerListener, err := network.ListenerForUrl(config.C.Server.ContainerApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = container.StartGrpc(ctx, dp, containerListener)
	if err != nil {
		logging.Logger.Panicf("failed to start container grpc server: %s", err)
	}

	microVmListener, err := network.ListenerForUrl(config.C.Server.MicroVmApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = microvm.StartGrpc(ctx, dp, microVmListener)
	if err != nil {
		logging.Logger.Panicf("failed to start micro vm grpc server: %s", err)
	}

	if config.C.Monitoring.Metrics != "" {
		metrics.StartMetricsServer(config.C.Monitoring.Metrics)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(cancel)
}
