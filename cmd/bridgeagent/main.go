package main

import (
	"beanstack/internal/bridgeagent/args"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"

	"github.com/mdlayher/sdnotify"
)

func main() {
	if os.Getuid() == 0 || os.Getgid() == 0 {
		panic("running as root")
	}

	notifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		panic(err) // TODO: handle better?
	}

	//goland:noinspection GoUnhandledErrorResult
	defer notifier.Close()

	_, cancel := context.WithCancel(context.Background())
	defer cancel()

	argsErr := args.Parse()
	logging.Init(args.IsProduction())

	if argsErr != nil {
		logging.Logger.Panicf("failed to parse args: %v", argsErr)
	}

	logging.Logger.Info("starting beanstack bridge agent")

	// this stays open until the process is killed
	//goland:noinspection GoResourceLeak
	tcp80 := os.NewFile(3, "tcp port 80")

	tcp80Listener, err := net.FileListener(tcp80)
	if err != nil {
		panic(err)
	}

	metadataHttpServer := http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			localaddr := request.Context().Value("localaddr")
			_, _ = writer.Write([]byte(fmt.Sprintf("localaddr: %s", localaddr)))
		}),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			logging.Logger.Infof("accepted connection to %s", c.LocalAddr())
			return context.WithValue(ctx, "localaddr", c.LocalAddr())
		},
	}

	go func() {
		err := metadataHttpServer.Serve(tcp80Listener)
		if err != nil {
			panic(err)
		}
	}()

	// TODO: start dhcp, dns and metadata agent

	err = notifier.Notify("READY=1")
	if err != nil {
		panic(err) // TODO: handle better?
	}

	shutdown.Wait(cancel)
}
