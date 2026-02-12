package main

import (
	"beanstack/internal/imagemanager/api"
	"beanstack/internal/imagemanager/args"
	"beanstack/internal/imagemanager/config"
	"beanstack/internal/imagemanager/images"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"errors"
	"os"

	"github.com/mdlayher/sdnotify"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack image manager")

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

	images.InitOci(config.C)
	images.InitKernel(config.C)
	images.InitRootFs(config.C)
	images.InitQcow2(config.C)

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(ctx, cancel)
}
