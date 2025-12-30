package main

import (
	"beanstack/internal/qemumanager/api"
	"beanstack/internal/qemumanager/args"
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/qemumanager/reconciler"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack qemu manager")

	err := config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	reconciler.Init(config.C)

	err = api.StartGrpc(ctx, config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	shutdown.Wait(cancel)
}
