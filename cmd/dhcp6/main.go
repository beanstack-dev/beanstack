package main

import (
	agentdhcp "beanstack/api/agent/dhcp"
	"beanstack/internal/dhcp6/advertiser"
	"beanstack/internal/dhcp6/args"
	"beanstack/internal/dhcp6/config"
	"beanstack/internal/dhcp6/server"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	conn, err := grpc.NewClient(config.C.AgentDhcpSocket, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating agent grpc client: %w", err)
	}

	go func() {
		<-ctx.Done()
		//goland:noinspection GoUnhandledErrorResult
		conn.Close()
	}()

	agent := agentdhcp.NewDhcpServiceClient(conn)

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
