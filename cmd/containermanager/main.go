package main

import (
	"beanstack/api/agent/container"
	"beanstack/internal/containermanager/api"
	"beanstack/internal/containermanager/args"
	"beanstack/internal/containermanager/config"
	"beanstack/internal/containermanager/manager"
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

	logging.Logger.Info("starting beanstack container manager")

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

	err = manager.Init(config.C, sdNotifier)
	if err != nil {
		logging.Logger.Panicf("failed to initialize container manager: %s", err)
	}

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	err = requestCurrentContainerStates(ctx)
	if err != nil {
		logging.Logger.Panicf("failed to request current container states: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(ctx, cancel)
}

func requestCurrentContainerStates(ctx context.Context) error {
	conn, err := grpc.NewClient(config.C.ContainerServerAgentApi, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}

	agentClient := container.NewContainerServiceClient(conn)

	_, err = agentClient.NotifyAboutContainerManagerRestart(ctx, &container.ContainerManagerRestartedRequest{})
	if err != nil {
		return fmt.Errorf("notifying agent about restart: %w", err)
	}

	return nil
}
