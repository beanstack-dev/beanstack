package main

import (
	"beanstack/api/agent/qemu"
	"beanstack/internal/qemumanager/api"
	"beanstack/internal/qemumanager/args"
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/qemumanager/manager"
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

type QemuManagerApp struct{}

func (a *QemuManagerApp) Name() string {
	return "QemuManager"
}

func (a *QemuManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *QemuManagerApp) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *QemuManagerApp) Serve(ctx context.Context, _ *ioc.DependencyProvider) error {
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

	err = requestCurrentInstanceStates(ctx)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to request current instance states: %s", err)
	}

	return nil
}

func (a *QemuManagerApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&QemuManagerApp{})
}

type eventHandler struct {
}

func (e *eventHandler) HandleEvent(event manager.VmEvent) {
	go func() {
		conn, err := grpc.NewClient(config.C.QemuServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
		if err != nil {
			logging.Logger.With("error", err).Error("creating grpc client")
		}
		//goland:noinspection GoUnhandledErrorResult
		defer conn.Close()

		agentClient := qemu.NewQemuServiceClient(conn)

		switch event := event.(type) {
		case manager.VmStartedEvent:
			_, err := agentClient.NotifyVmStarted(context.TODO(), &qemu.NotifyVmStartedRequest{
				Id:              event.InstanceId.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.VmStoppedEvent:
			_, err := agentClient.NotifyVmStopped(context.TODO(), &qemu.NotifyVmStoppedRequest{
				Id:              event.InstanceId.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
				Guest:           event.GuestInitiated,
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.VmRestartedEvent:
			_, err := agentClient.NotifyVmRestarted(context.TODO(), &qemu.NotifyVmRestartedRequest{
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

func requestCurrentInstanceStates(ctx context.Context) error {
	conn, err := grpc.NewClient(config.C.QemuServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	agentClient := qemu.NewQemuServiceClient(conn)

	_, err = agentClient.NotifyAboutQemuManagerRestart(ctx, &qemu.QemuManagerRestartedRequest{})
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
