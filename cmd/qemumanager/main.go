package main

import (
	"beanstack/api/agent/qemu"
	"beanstack/api/agent/qemu/qemuconnect"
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

	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/The127/ioc"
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

func (a *QemuManagerApp) Serve(ctx context.Context, dp *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(ctx, config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	manager.Init(config.C, ioc.GetDependency[clock.Service](dp), &eventHandler{ctx: ctx, agentAPI: config.C.QemuServerAgentAPI})

	listener, err := network.ListenerForURL(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartConnect(ctx, listener)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start api server: %s", err)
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
	ctx      context.Context
	agentAPI string
}

func (e *eventHandler) HandleEvent(event manager.VMEvent) {
	go func() {
		conn, err := network.NewConnectConn(e.agentAPI, nil)
		if err != nil {
			logging.Logger.With("error", err).Error("creating agent client")
			return
		}
		defer logging.CloseAndLog(e.ctx, conn, "agent connection")

		agentClient := qemuconnect.NewQemuServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

		switch event := event.(type) {
		case manager.VMStartedEvent:
			_, err := agentClient.NotifyVMStarted(e.ctx, connect.NewRequest(&qemu.NotifyVMStartedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
			}))
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.VMStoppedEvent:
			_, err := agentClient.NotifyVMStopped(e.ctx, connect.NewRequest(&qemu.NotifyVMStoppedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
				Guest:           event.GuestInitiated,
			}))
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		case manager.VMRestartedEvent:
			_, err := agentClient.NotifyVMRestarted(e.ctx, connect.NewRequest(&qemu.NotifyVMRestartedRequest{
				Id:              event.InstanceID.String(),
				UnixTimestampMs: uint64(event.Timestamp.UnixMilli()),
				Guest:           event.GuestInitiated,
			}))
			if err != nil {
				logging.Logger.With("error", err).Error("calling agent")
			}
		}
	}()
}

func requestCurrentInstanceStates(ctx context.Context) error {
	conn, err := network.NewConnectConn(config.C.QemuServerAgentAPI, nil)
	if err != nil {
		return fmt.Errorf("creating agent client: %w", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent connection")

	agentClient := qemuconnect.NewQemuServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = agentClient.NotifyAboutQemuManagerRestart(ctx, connect.NewRequest(&qemu.QemuManagerRestartedRequest{}))
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
