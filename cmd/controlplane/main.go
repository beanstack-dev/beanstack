package main

import (
	"beanstack/internal/controlplane/args"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/utils/logging"
	"fmt"
)

func main() {
	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack control plane")

	err := config.Init()
	if err != nil {
		panic(fmt.Errorf("failed to initialize config: %w", err))
	}

	println("Hello from control plane")
}
