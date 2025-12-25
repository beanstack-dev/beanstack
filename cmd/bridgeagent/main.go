package main

import (
	"beanstack/internal/bridgeagent/args"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack bridge agent")

	shutdown.Wait(cancel)
}
