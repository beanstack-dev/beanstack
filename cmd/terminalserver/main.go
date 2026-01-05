package main

import (
	"beanstack/api/agent/terminal"
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"unsafe"

	"github.com/mdlayher/sdnotify"
	"golang.org/x/sys/unix"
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

	port := tcpListener.Addr().(*net.TCPAddr).Port

	logging.Logger.Infof("starting terminal server at %s", tcpListener.Addr().String())

	notifyAgent(ctx, port)

	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	p := newProxy(tcpListener, args.GetIdleTimeout(), args.GetTerminalSocketPath())

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	p.start()

loop:
	for {
		sig := <-sigs
		switch sig {
		case syscall.SIGHUP:
			notifyReloadingSd(sdNotifier)
			notifyAgent(ctx, port)
			err = sdNotifier.Notify(sdnotify.Ready)
			if err != nil {
				logging.Logger.Panicf("failed to notify systemd")
			}

		case syscall.SIGTERM, syscall.SIGINT:
			break loop
		}
	}

	// TODO: stop the proxy somehow and then wait for it?

	os.Exit(0)
}

func notifyAgent(ctx context.Context, port int) {
	conn, err := grpc.NewClient(args.GetAgentTerminalApi(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logging.Logger.Panicf("failed to create agent terminal client: %s", err)
	}

	terminalServiceClient := terminal.NewTerminalServiceClient(conn)

	_, err = terminalServiceClient.NotifyTerminalServerStarted(ctx, &terminal.TerminalServerStartedRequest{
		InstanceId: args.GetInstanceId(),
		Port:       int32(port),
	})
	if err != nil {
		logging.Logger.Panicf("failed to notify agent terminal server started: %s", err)
	}

	err = conn.Close()
	if err != nil {
		logging.Logger.Panicf("failed to close agent terminal client: %s", err)
	}

}

func notifyReloadingSd(sdNotifier *sdnotify.Notifier) {
	var ts syscall.Timespec
	_, _, err := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, unix.CLOCK_MONOTONIC, uintptr(unsafe.Pointer(&ts)), 0)
	if err != 0 {
		logging.Logger.Panicf("failed to get monotonic time: %v", err)
	}

	usec := ts.Nano() / 1000

	err2 := sdNotifier.Notify(sdnotify.Reloading, fmt.Sprintf("MONOTONIC_USEC=%d", usec))
	if err2 != nil {
		logging.Logger.Panicf("failed to notify systemd: %v", err)
	}
}
