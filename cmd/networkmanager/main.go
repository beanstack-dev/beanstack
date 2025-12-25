package main

import (
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack network manager")

	err := config.Init()
	if err != nil {
		panic(fmt.Errorf("failed to initialize config: %w", err))
	}

	shutdown.Wait(cancel)
}
