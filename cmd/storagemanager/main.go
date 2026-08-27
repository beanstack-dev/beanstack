package main

import (
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/storagemanager/api"
	"beanstack/internal/storagemanager/args"
	"beanstack/internal/storagemanager/config"
	"beanstack/internal/storagemanager/manager"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type StorageManagerApp struct{}

func (a *StorageManagerApp) Name() string {
	return "StorageManager"
}

func (a *StorageManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *StorageManagerApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	return nil
}

func (a *StorageManagerApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener, manager.New(config.C.VolumeServiceApi))
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start grpc server: %s", err)
	}

	return nil
}

func (a *StorageManagerApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&StorageManagerApp{})
}
