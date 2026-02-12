package main

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/supervisor/api"
	"beanstack/internal/supervisor/args"
	"beanstack/internal/supervisor/config"
	"beanstack/internal/supervisor/health"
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

	logging.Logger.Info("starting beanstack supervisor")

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

	health.StartHealthServer(config.C.HealthApi)

	apiListener, err := network.ListenerForUrl(config.C.SupervisorApi)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, apiListener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(cancel)
	shutdown.Wait(ctx, cancel)
}
