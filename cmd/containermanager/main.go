package main

import (
	"beanstack/api/agent/container"
	"beanstack/internal/containermanager/api"
	"beanstack/internal/containermanager/args"
	"beanstack/internal/containermanager/config"
	"beanstack/internal/containermanager/manager"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"
	"os"

	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/mdlayher/sdnotify"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type ContainerManagerApp struct{}

func (a *ContainerManagerApp) Name() string {
	return "ContainerManager"
}

func (a *ContainerManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	return nil
}

func (a *ContainerManagerApp) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *ContainerManagerApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	sdNotifier := ioc.GetDependency[*sdnotify.Notifier](dp)

	err = manager.Init(config.C, ioc.GetDependency[clock.Service](dp), sdNotifier, &eventHandler{})
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to initialize container manager: %s", err)
	}

	listener, err := network.ListenerForURL(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartConnect(ctx, listener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start grpc server: %s", err)
	}

	err = requestCurrentContainerStates(ctx)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to request current container states: %s", err)
	}

	return nil
}

func (a *ContainerManagerApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == manager.IDMapHelperArg {
		select {}
	}

	app.Exec(&ContainerManagerApp{})
}

type eventHandler struct{}

func (e *eventHandler) HandleEvent(event manager.ContainerEvent) {
	go func() {
		conn, err := grpc.NewClient(config.C.ContainerServerAgentAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
		if err != nil {
			logging.Logger.With("error", err).Error("creating grpc client")
		}
		defer logging.CloseAndLog(context.Background(), conn, "agent connection")

		agentClient := container.NewContainerServiceClient(conn)

		switch event := event.(type) {
		case manager.ContainerStartedEvent:
			_, err := agentClient.NotifyContainerStarted(context.TODO(), &container.NotifyContainerStartedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.ContainerStoppedEvent:
			_, err := agentClient.NotifyContainerStopped(context.TODO(), &container.NotifyContainerStoppedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.ContainerRestartedEvent:
			_, err := agentClient.NotifyContainerRestarted(context.TODO(), &container.NotifyContainerRestartedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			})
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		}
	}()
}

func requestCurrentContainerStates(ctx context.Context) error {
	conn, err := grpc.NewClient(config.C.ContainerServerAgentAPI, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	agentClient := container.NewContainerServiceClient(conn)

	_, err = agentClient.NotifyAboutContainerManagerRestart(ctx, &container.ContainerManagerRestartedRequest{})
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
