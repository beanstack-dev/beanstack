package main

import (
	"beanstack/internal/networkmanager/api"
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack network manager")

	err := config.Init()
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

	shutdown.Wait(cancel)
}
