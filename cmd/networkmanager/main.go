package main

import (
	"beanstack/internal/networkmanager/args"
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

	shutdown.Wait(cancel)
}
