package main

import (
	"beanstack/api/agent/terminal"
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/The127/go-clock"
	"github.com/mdlayher/sdnotify"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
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
		logging.FromContext(ctx).Panicf("failed to initialize config: %s", err)
	}

	sdNotifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.FromContext(ctx).Panicf("failed to create systemd notifier: %v", err)
	}

	defer logging.CloseAndLog(ctx, sdNotifier, "systemd notify socket")

	tcpListener, err := net.Listen("tcp", "0.0.0.0:0") //nolint:gosec // Clients reach the console over the network; unauthenticated, see the review backlog.
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	port := tcpListener.Addr().(*net.TCPAddr).Port

	logging.FromContext(ctx).Infof("starting terminal server at %s", tcpListener.Addr().String())

	notifyAgent(ctx, port)

	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to notify systemd")
	}

	clk := clock.NewSystemClock()

	var terminalConn io.ReadWriteCloser
	if args.IsSocketPassing() {
		terminalConn, err = handleSocketPassing(clk, args.GetTerminalSocketPath())
	} else {
		terminalConn, err = net.DialUnix("unix", nil, &net.UnixAddr{Net: "unix", Name: args.GetTerminalSocketPath()})
	}

	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create terminal listener: %s", err)
	}

	defer logging.CloseAndLog(ctx, terminalConn, "terminal listener")

	p := newProxy(clk, tcpListener, args.GetIdleTimeout(), terminalConn)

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
				logging.FromContext(ctx).Panicf("failed to notify systemd")
			}

		case syscall.SIGTERM, syscall.SIGINT:
			break loop
		}
	}

	// TODO: stop the proxy somehow and then wait for it?

	os.Exit(0)
}

const (
	SocketPassingClientReady = "requesting-fd"
	SocketPassingServerSend  = "sending-fd"
)

func handleSocketPassing(clk clock.Service, socketPath string) (io.ReadWriteCloser, error) {
	requestConn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Net: "unixgram", Name: socketPath})
	if err != nil {
		return nil, fmt.Errorf("dialing socket: %w", err)
	}
	defer logging.CloseAndLog(context.Background(), requestConn, "terminal request socket")

	err = requestConn.SetReadDeadline(clk.Now().Add(5 * time.Second))
	if err != nil {
		return nil, fmt.Errorf("setting read deadline: %w", err)
	}

	_, _, err = requestConn.WriteMsgUnix([]byte(SocketPassingClientReady), nil, nil)
	if err != nil {
		return nil, fmt.Errorf("initiating socket passing: %w", err)
	}

	b := make([]byte, 128)
	oob := make([]byte, unix.CmsgSpace(4*5)) // space for 5 FD, enough for these tests

	n, oobn, _, _, err := requestConn.ReadMsgUnix(b, oob)
	if err != nil {
		return nil, fmt.Errorf("failed to read: %w", err)
	}

	responseMsg := string(b[:n])
	if responseMsg != SocketPassingServerSend {
		return nil, fmt.Errorf("unexpected response message: %s", responseMsg)
	}

	cms, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, fmt.Errorf("failed to parse socket control messages: %w", err)
	}

	var receivedFds []int

	for _, cm := range cms {
		fds, err := unix.ParseUnixRights(&cm)
		if err != nil {
			continue
		}

		if len(fds) > 0 {
			receivedFds = append(receivedFds, fds...)
		}
	}

	if len(receivedFds) != 1 {
		return nil, fmt.Errorf("expected exactly one FD, got %d", len(receivedFds))
	}

	conn := os.NewFile(uintptr(receivedFds[0]), "terminal-socket")

	return conn, nil
}

func notifyAgent(ctx context.Context, port int) {
	conn, err := grpc.NewClient(args.GetAgentTerminalAPI(), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithStatsHandler(otelgrpc.NewClientHandler()))
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create agent terminal client: %s", err)
	}
	defer logging.CloseAndLog(ctx, conn, "agent terminal connection")

	terminalServiceClient := terminal.NewTerminalServiceClient(conn)

	_, err = terminalServiceClient.NotifyTerminalServerStarted(ctx, &terminal.TerminalServerStartedRequest{
		InstanceId: args.GetInstanceID(),
		Port:       int32(port), //nolint:gosec // TCP ports from a bound listener are at most 65535.
	})
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to notify agent terminal server started: %s", err)
	}

	err = conn.Close()
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to close agent terminal client: %s", err)
	}
}

func notifyReloadingSd(sdNotifier *sdnotify.Notifier) {
	var ts unix.Timespec

	err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts)
	if err != nil {
		logging.Logger.Panicf("failed to get monotonic time: %v", err)
	}

	usec := ts.Nano() / 1000

	err = sdNotifier.Notify(sdnotify.Reloading, fmt.Sprintf("MONOTONIC_USEC=%d", usec))
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd: %v", err)
	}
}
