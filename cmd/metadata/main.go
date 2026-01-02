package main

import (
	"beanstack/internal/metadata/api"
	"beanstack/internal/metadata/args"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	argsErr := args.Parse()
	logging.Init(args.IsProduction())

	if argsErr != nil {
		logging.Logger.Panicf("failed to parse args: %v", argsErr)
	}

	logging.Logger.Info("starting beanstack metadata service")

	api.StartMetadataServer("0.0.0.0:8080")

	shutdown.Wait(cancel)
}
