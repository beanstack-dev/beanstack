package main

import (
	"beanstack/api/agent/microvm"
	"beanstack/internal/firecrackermanager/api"
	"beanstack/internal/firecrackermanager/args"
	"beanstack/internal/firecrackermanager/config"
	"beanstack/internal/firecrackermanager/manager"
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

	logging.Logger.Info("starting beanstack firecracker manager")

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

	manager.Init(config.C)

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	err = requestCurrentMicroVmStates(ctx)
	if err != nil {
		logging.Logger.Panicf("failed to request current micro vm states: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(ctx, cancel)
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
