package main

import (
	"beanstack/internal/metadata/api"
	"beanstack/internal/metadata/args"
	"beanstack/internal/metadata/config"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type MetadataApp struct{}

func (a *MetadataApp) Name() string {
	return "Metadata"
}

func (a *MetadataApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *MetadataApp) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *MetadataApp) Serve(ctx context.Context, _ *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(ctx, config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	api.StartMetadataServer(config.C.MetadataBaseAddress, config.C.ExtensionRelaySocket, config.C.AgentMetadataSocket)

	return nil
}

func (a *MetadataApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&MetadataApp{})
}
