package main

import (
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/dhcp6/advertiser"
	"beanstack/internal/dhcp6/args"
	"beanstack/internal/dhcp6/config"
	"beanstack/internal/dhcp6/server"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
)

type Dhcp6App struct{}

func (a *Dhcp6App) Name() string {
	return "Dhcp6"
}

func (a *Dhcp6App) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *Dhcp6App) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *Dhcp6App) Serve(ctx context.Context, _ *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(ctx, config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	conn, err := network.NewConnectConn(config.C.AgentDhcpSocket, nil)
	if err != nil {
		return fmt.Errorf("creating agent client: %w", err)
	}

	go func() {
		<-ctx.Done()
		logging.CloseAndLog(ctx, conn, "agent connection")
	}()

	agent := dhcpconnect.NewDhcpServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	err = server.Start(ctx, agent, config.C.MetadataBaseAddress, net.HardwareAddr(config.C.ServerMacAddress))
	if err != nil {
		return fmt.Errorf("starting dhcpv6 server: %w", err)
	}

	err = advertiser.Start(ctx, agent, config.C.Interface, config.C.MetadataBaseAddress, config.C.MetadataIpv6Address)
	if err != nil {
		return fmt.Errorf("starting router advertiser: %w", err)
	}

	return nil
}

func (a *Dhcp6App) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&Dhcp6App{})
}
