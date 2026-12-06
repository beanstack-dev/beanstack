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

type DNSApp struct{}

func (a *DNSApp) Name() string {
	return "Dns"
}

func (a *DNSApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *DNSApp) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *DNSApp) Serve(ctx context.Context, _ *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(ctx, config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	err = server.Start(ctx, config.C.AgentDNSSocket, config.C.MetadataBaseAddress)
	if err != nil {
		return fmt.Errorf("starting dns server: %w", err)
	}

	return nil
}

func (a *DNSApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&DNSApp{})
}
