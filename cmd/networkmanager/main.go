package main

import (
	"beanstack/internal/networkmanager/api"
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"

	"github.com/mdlayher/sdnotify"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack network manager")

	sdNotifier, err := sdnotify.New()
	if err != nil {
		logging.Logger.Panicf("failed to create systemd notifier: %v", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer sdNotifier.Close()

	err = config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener, config.C)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(cancel)
}
