package main

import (
	"beanstack/api/agent/terminal"
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"context"
	"net"

	"github.com/mdlayher/sdnotify"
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

	sdNotifier, err := sdnotify.New()
	if err != nil {
		logging.Logger.Panicf("failed to create systemd notifier: %v", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer sdNotifier.Close()

	tcpListener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	logging.Logger.Infof("starting terminal server at %s", tcpListener.Addr().String())

	conn, err := grpc.NewClient(args.GetAgentTerminalApi(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Panicf("failed to create agent terminal client: %s", err)
	}

	terminalServiceClient := terminal.NewTerminalServiceClient(conn)

	_, err = terminalServiceClient.NotifyTerminalServerStarted(ctx, &terminal.TerminalServerStartedRequest{
		InstanceId: args.GetInstanceId(),
		Port:       int32(tcpListener.Addr().(*net.TCPAddr).Port),
	})
	if err != nil {
		logging.Logger.Panicf("failed to notify agent terminal server started: %s", err)
	}

	err = conn.Close()
	if err != nil {
		logging.Logger.Panicf("failed to close agent terminal client: %s", err)
	}

	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	p := newProxy(tcpListener, args.GetIdleTimeout(), args.GetTerminalSocketPath())

	p.start()
	p.wait()
}
