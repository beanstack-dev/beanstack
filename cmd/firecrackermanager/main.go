package main

import (
	"beanstack/api/agent/microvm"
	"beanstack/internal/firecrackermanager/api"
	"beanstack/internal/firecrackermanager/args"
	"beanstack/internal/firecrackermanager/config"
	"beanstack/internal/firecrackermanager/manager"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type FirecrackerManagerApp struct{}

func (a *FirecrackerManagerApp) Name() string {
	return "FirecrackerManager"
}

func (a *FirecrackerManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *FirecrackerManagerApp) Setup(ctx context.Context, dc *ioc.DependencyCollection) error {
	return nil
}

func (a *FirecrackerManagerApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	manager.Init(config.C)

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start grpc server: %s", err)
	}

	err = requestCurrentMicroVmStates(ctx)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to request current micro vm states: %s", err)
	}

	return nil
}

func (a *FirecrackerManagerApp) Run(ctx context.Context, cancel context.CancelFunc, dp *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&FirecrackerManagerApp{})
}

func requestCurrentMicroVmStates(ctx context.Context) error {
	conn, err := grpc.NewClient(config.C.MicroVmServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := microvm.NewMicroVmServiceClient(conn)
	_, err = agentClient.NotifyAboutMicroVmManagerRestart(ctx, &microvm.MicroVmManagerRestartedRequest{})
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
