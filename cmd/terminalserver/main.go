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

	args.Parse()
	logging.Init(args.IsProduction())

	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		panic(err)
	}

	println(listener.Addr().(*net.TCPAddr).Port)

	err = listener.Close()
	if err != nil {
		panic(err)
	}

	shutdown.Wait(cancel)
}
