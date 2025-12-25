package main

import (
	"beanstack/internal/bridgeagent/args"
	"beanstack/internal/utils/shutdown"
	"context"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()

	shutdown.Wait(cancel)
}
