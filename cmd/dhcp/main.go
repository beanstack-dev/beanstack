package main

import (
	"beanstack/internal/dhcp/args"
	"beanstack/internal/dhcp/config"
	"beanstack/internal/dhcp/server"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type DhcpApp struct{}

func (a *DhcpApp) Name() string {
	return "Dhcp"
}

func (a *DhcpApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *DhcpApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	return nil
}

func (a *DhcpApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	err = server.Start(ctx, config.C.AgentDhcpSocket, config.C.ListenAddress)
	if err != nil {
		return fmt.Errorf("starting dhcp server: %w", err)
	}

	return nil
}

func (a *DhcpApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&DhcpApp{})
}
