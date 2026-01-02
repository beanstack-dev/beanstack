package main

import (
	"beanstack/internal/metadata/api"
	"beanstack/internal/metadata/args"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"errors"
	"os"

	"github.com/mdlayher/sdnotify"
)

func main() {
	if os.Getuid() == 0 || os.Getgid() == 0 {
		panic("running as root")
	}

	notifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(err) // TODO: handle better?
	}

	//goland:noinspection GoUnhandledErrorResult
	defer notifier.Close()

	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	argsErr := args.Parse()
	logging.Init(args.IsProduction())

	if argsErr != nil {
		logging.Logger.Panicf("failed to parse args: %v", argsErr)
	}

	logging.Logger.Info("starting beanstack metadata service")

	api.StartMetadataServer("0.0.0.0:8080")

	err = notifier.Notify("READY=1")
	if err != nil {
		panic(err) // TODO: handle better?
	}

	shutdown.Wait(cancel)
}
