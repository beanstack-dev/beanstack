package main

import (
	"beanstack/internal/metadata/api"
	"beanstack/internal/metadata/args"
	"beanstack/internal/metadata/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack metadata service")

	err := config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	api.StartMetadataServer(config.C.MetadataEndpoint)

	shutdown.Wait(cancel)
}
