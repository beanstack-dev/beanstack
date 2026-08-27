package main

import (
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"beanstack/internal/volumeservice/api"
	"beanstack/internal/volumeservice/args"
	"beanstack/internal/volumeservice/config"
	"beanstack/internal/volumeservice/manager"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type VolumeServiceApp struct{}

func (a *VolumeServiceApp) Name() string {
	return "VolumeService"
}

func (a *VolumeServiceApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *VolumeServiceApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	return nil
}

func (a *VolumeServiceApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener, manager.New(config.C.VolumeStorageDirectory))
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start grpc server: %s", err)
	}

	return nil
}

func (a *VolumeServiceApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&VolumeServiceApp{})
}
