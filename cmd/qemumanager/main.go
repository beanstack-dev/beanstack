package main

import (
	"beanstack/api/agent/qemu"
	"beanstack/internal/qemumanager/api"
	"beanstack/internal/qemumanager/args"
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/qemumanager/manager"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/mdlayher/sdnotify"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack qemu manager")

	sdNotifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.Logger.Panicf("failed to create systemd notifier: %v", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer sdNotifier.Close()

	err = config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	err = healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to start health server: %s", err)
	}

	manager.Init(config.C, &eventHandler{})

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	err = requestCurrentInstanceStates(ctx)
	if err != nil {
		logging.Logger.Panicf("failed to request current instance states: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(ctx, cancel)
}

type eventHandler struct {
}

func (e *eventHandler) HandleEvent(event manager.VmEvent) {
	go func() {
		conn, err := grpc.NewClient(config.C.QemuServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			logging.Logger.With("error", err).Error("creating grpc client")
		}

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
	conn, err := grpc.NewClient(config.C.QemuServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := qemu.NewQemuServiceClient(conn)

	_, err = agentClient.NotifyAboutQemuManagerRestart(ctx, &qemu.QemuManagerRestartedRequest{})
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
