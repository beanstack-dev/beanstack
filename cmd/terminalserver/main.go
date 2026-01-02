package main

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"beanstack/internal/utils/shutdown"
	"context"
	"net"
)

func main() {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := args.Parse()
	logging.Init(args.IsProduction())
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	println(listener.Addr().(*net.TCPAddr).Port)

	err = listener.Close()
	if err != nil {
		logging.Logger.Panicf("failed to close listener: %s", err)
	}

	shutdown.Wait(cancel)
}
