package main

import (
	"beanstack/internal/containermanager/api"
	"beanstack/internal/containermanager/args"
	"beanstack/internal/containermanager/config"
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

	logging.Logger.Info("starting beanstack container manager")

	err := config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	// TODO: request current container szates

	shutdown.Wait(cancel)
}
