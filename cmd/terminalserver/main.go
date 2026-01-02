package main

import (
	"beanstack/api/agent/terminal"
	"beanstack/internal/shared/logging"
	"beanstack/internal/terminalserver/args"
	"beanstack/internal/utils/shutdown"
	"context"
	"io"
	"net"
	"sync"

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

	startProxy(tcpListener, args.GetTerminalSocketPath())

	shutdown.Wait(cancel)
}

// startProxy handles one active connection at a time.
// If a new connection arrives, the previous one is closed.
func startProxy(tcpListener net.Listener, terminalSocketPath string) {
	var mu sync.Mutex
	var activeClient net.Conn

	for {
		client, err := tcpListener.Accept()
		if err != nil {
			logging.Logger.Errorf("failed to accept TCP client: %s", err)
			continue
		}

		mu.Lock()
		// If there's already an active client, close it
		if activeClient != nil {
			logging.Logger.Infof("closing existing client %s for new connection %s", activeClient.RemoteAddr(), client.RemoteAddr())
			_ = activeClient.Close()
		}
		activeClient = client
		mu.Unlock()

		go func(c net.Conn) {
			// set up close handling
			defer func() {
				mu.Lock()
				if activeClient == c {
					activeClient = nil
				}
				mu.Unlock()
				_ = c.Close()
			}()

			terminalConn, err := net.Dial("unix", terminalSocketPath)
			if err != nil {
				logging.Logger.Errorf("failed to connect to terminal socket: %s", err)
				return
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
