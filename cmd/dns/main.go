package main

import (
	"beanstack/internal/dns/args"
	"beanstack/internal/dns/config"
	"beanstack/internal/dns/server"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

type DnsApp struct{}

func (a *DnsApp) Name() string {
	return "Dns"
}

func (a *DnsApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *DnsApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	return nil
}

func (a *DnsApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	err = server.Start(ctx, config.C.AgentDnsSocket, config.C.MetadataBaseAddress)
	if err != nil {
		return fmt.Errorf("starting dns server: %w", err)
	}

	return nil
}

func (a *DnsApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&DnsApp{})
}
