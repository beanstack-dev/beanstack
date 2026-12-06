package main

import (
	"beanstack/api/agent/microvm"
	"beanstack/internal/microvmmanager/api"
	"beanstack/internal/microvmmanager/args"
	"beanstack/internal/microvmmanager/config"
	"beanstack/internal/microvmmanager/manager"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type MicroVmManagerApp struct{}

func (a *MicroVmManagerApp) Name() string {
	return "MicroVmManager"
}

func (a *MicroVmManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *MicroVmManagerApp) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *MicroVmManagerApp) Serve(ctx context.Context, _ *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	manager.Init(config.C, &eventHandler{})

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

func (a *MicroVmManagerApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&MicroVmManagerApp{})
}

type eventHandler struct{}

func (e *eventHandler) HandleEvent(event manager.VmEvent) {
	go func() {
		conn, err := grpc.NewClient(config.C.MicroVmServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
		if err != nil {
			logging.Logger.With("error", err).Error("creating grpc client")
			return
		}
		defer logging.CloseAndLog(context.Background(), conn, "agent connection")

		agentClient := microvm.NewMicroVmServiceClient(conn)

		switch event := event.(type) {
		case manager.VmStartedEvent:
			_, err := agentClient.NotifyMicroVMStarted(context.TODO(), &microvm.NotifyMicroVMStartedRequest{
				Id:              event.InstanceId.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.VmStoppedEvent:
			_, err := agentClient.NotifyMicroVMStopped(context.TODO(), &microvm.NotifyMicroVMStoppedRequest{
				Id:              event.InstanceId.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
				Guest:           event.GuestInitiated,
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.VmRestartedEvent:
			_, err := agentClient.NotifyMicroVMRestarted(context.TODO(), &microvm.NotifyMicroVMRestartedRequest{
				Id:              event.InstanceId.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
				Guest:           event.GuestInitiated,
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		}
	}()
}

func requestCurrentMicroVmStates(ctx context.Context) error {
	conn, err := grpc.NewClient(config.C.MicroVmServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	agentClient := microvm.NewMicroVmServiceClient(conn)

	_, err = agentClient.NotifyAboutMicroVMManagerRestart(ctx, &microvm.NotifyAboutMicroVMManagerRestartRequest{})
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
