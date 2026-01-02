package main

import (
	"beanstack/api/agent/terminal"
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"beanstack/internal/utils/shutdown"
	"context"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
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

	logging.Logger.Infof("starting terminal server on port %d", listener.Addr().String())

	conn, err := grpc.NewClient(args.GetAgentTerminalApi(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Panicf("failed to create agent terminal client: %s", err)
	}

	terminalServiceClient := terminal.NewTerminalServiceClient(conn)

	_, err = terminalServiceClient.NotifyTerminalServerStarted(ctx, &terminal.TerminalServerStartedRequest{
		InstanceId: args.GetInstanceId(),
		Port:       int32(listener.Addr().(*net.TCPAddr).Port),
	})
	if err != nil {
		logging.Logger.Panicf("failed to notify agent terminal server started: %s", err)
	}

	err = conn.Close()
	if err != nil {
		logging.Logger.Panicf("failed to close agent terminal client: %s", err)
	}

	err = listener.Close()
	if err != nil {
		logging.Logger.Panicf("failed to close listener: %s", err)
	}

	shutdown.Wait(cancel)
}
