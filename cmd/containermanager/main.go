package main

import (
	"beanstack/api/agent/container"
	"beanstack/api/agent/container/containerconnect"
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

	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/The127/ioc"
	"github.com/mdlayher/sdnotify"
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
	err := healthCheck.RunHealthServer(ctx, config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	sdNotifier := ioc.GetDependency[*sdnotify.Notifier](dp)

	err = manager.Init(config.C, ioc.GetDependency[clock.Service](dp), sdNotifier, &eventHandler{ctx: ctx, agentAPI: config.C.ContainerServerAgentAPI})
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to initialize container manager: %s", err)
	}

	listener, err := network.ListenerForURL(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartConnect(ctx, listener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start api server: %s", err)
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

type eventHandler struct {
	ctx      context.Context
	agentAPI string
}

func (e *eventHandler) HandleEvent(event manager.ContainerEvent) {
	go func() {
		conn, err := network.NewConnectConn(e.agentAPI, nil)
		if err != nil {
			logging.Logger.With("error", err).Error("creating agent client")
			return
		}
		defer logging.CloseAndLog(e.ctx, conn, "agent connection")

		agentClient := containerconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		switch event := event.(type) {
		case manager.ContainerStartedEvent:
			_, err := agentClient.NotifyContainerStarted(e.ctx, connect.NewRequest(&container.NotifyContainerStartedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			}))
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.ContainerStoppedEvent:
			_, err := agentClient.NotifyContainerStopped(e.ctx, connect.NewRequest(&container.NotifyContainerStoppedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			}))
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.ContainerRestartedEvent:
			_, err := agentClient.NotifyContainerRestarted(e.ctx, connect.NewRequest(&container.NotifyContainerRestartedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			}))
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		}
	}()
}

func requestCurrentContainerStates(ctx context.Context) error {
	conn, err := network.NewConnectConn(config.C.ContainerServerAgentAPI, nil)
	if err != nil {
		return fmt.Errorf("creating agent client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	agentClient := containerconnect.NewContainerServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = agentClient.NotifyAboutContainerManagerRestart(ctx, connect.NewRequest(&container.ContainerManagerRestartedRequest{}))
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
