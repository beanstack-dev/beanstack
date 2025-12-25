package main

import (
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack network manager")

	err := config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	shutdown.Wait(cancel)
}
