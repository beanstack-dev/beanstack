package main

import (
	"beanstack/api/agent/terminal"
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"context"
	"io"
	"log"
	"net"
	"time"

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

	startProxy(tcpListener, args.GetTerminalSocketPath())
}

// startProxy handles one active connection at a time.
// If a new connection arrives, the previous one is closed.
func startProxy(tcpListener net.Listener, terminalSocketPath string) {
	var activeClient net.Conn
	idleTimer := time.NewTimer(args.GetIdleTimeout())

	for {
		// Use Accept with a short timeout so we can check the idleTimer
		err := tcpListener.(*net.TCPListener).SetDeadline(time.Now().Add(1 * time.Second))
		if err != nil {
			logging.Logger.Panicf("failed to set listener deadline: %s", err)
		}

		client, err := tcpListener.Accept()
		if err != nil {
			// Check if idleTimer fired
			select {
			case <-idleTimer.C:
				// idleTimer fired, no client connected for the timeout, we can shutdown
				log.Printf("no client connected for %s, shutting down", args.GetIdleTimeout())

				if activeClient != nil {
					_ = activeClient.Close()
					activeClient = nil
				}

				return
			default:
				// just a timeout, loop again
				continue
			}
		}

		// Reset idle timer when a client connects
		if !idleTimer.Stop() {
			<-idleTimer.C
		}
		idleTimer.Reset(args.GetIdleTimeout())

		// If there's already an active client, close it
		if activeClient != nil {
			logging.Logger.Infof("closing existing client %s for new connection %s", activeClient.RemoteAddr(), client.RemoteAddr())
			_ = activeClient.Close()
		}
		activeClient = client

		go func(c net.Conn) {
			// set up close handling
			defer func() {
				if activeClient == c {
					activeClient = nil
				}
				_ = c.Close()
			}()

			terminalConn, err := net.Dial("unix", terminalSocketPath)
			if err != nil {
				logging.Logger.Panicf("failed to connect to terminal socket: %s", err)
			}
			//goland:noinspection GoUnhandledErrorResult
			defer terminalConn.Close()

			logging.Logger.Infof("proxying client %s to terminal", c.RemoteAddr())

			// Bidirectional copy
			done := make(chan struct{}, 2)
			go func() {
				_, err := io.Copy(terminalConn, c)
				if err != nil {
					logging.Logger.Panicf("failed to copy from client to terminal: %s", err)
				}
				done <- struct{}{}
			}()
			go func() {
				_, err := io.Copy(c, terminalConn)
				if err != nil {
					logging.Logger.Panicf("failed to copy from terminal to client: %s", err)
				}
				done <- struct{}{}
			}()
			<-done

			logging.Logger.Infof("client %s disconnected", c.RemoteAddr())
		}(client)
	}
}
