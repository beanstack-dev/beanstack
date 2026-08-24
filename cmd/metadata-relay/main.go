package main

import (
	"beanstack/internal/metadatarelay/api"
	"beanstack/internal/metadatarelay/args"
	"beanstack/internal/metadatarelay/config"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type MetadataRelayApp struct{}

func (a *MetadataRelayApp) Name() string {
	return "MetadataRelay"
}

func (a *MetadataRelayApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *MetadataRelayApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	return nil
}

func (a *MetadataRelayApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	err = api.StartRelayServer(config.C.SocketPath, config.C.ExtensionServerAddress, config.C.SharedSecret)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start relay server: %s", err)
	}

	return nil
}

func (a *MetadataRelayApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&MetadataRelayApp{})
}
