package main

import (
	"beanstack/internal/qemumanager/api"
	"beanstack/internal/qemumanager/args"
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/qemumanager/reconciler"
	"beanstack/internal/utils/files"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack qemu manager")

	err := config.Init()
	if err != nil {
		panic(fmt.Errorf("failed to initialize config: %w", err))
	}

	reconciler.Init(config.C)

	exists, err := files.Exists(config.C.SocketPath)
	if err != nil {
		panic(err)
	}

	if exists {
		panic(fmt.Errorf("socket path %s exists already", config.C.SocketPath))
	}

	err = api.StartGrpc(ctx, config.C.SocketPath)
	if err != nil {
		panic(err)
	}

	shutdown.Wait(cancel)
}
