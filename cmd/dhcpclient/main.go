package main

import (
	"beanstack/internal/dhcpclient"
	"beanstack/internal/dhcpclient/args"
	"beanstack/internal/shared/logging"
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/The127/go-clock"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err := args.Parse()

	logging.Init(args.IsProduction())

	if err != nil {
		logging.FromContext(ctx).Panicf("failed to initialize config: %s", err)
	}

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigs
		cancel()
	}()

	err = dhcpclient.Run(ctx, logging.FromContext(ctx), clock.NewSystemClock(), args.GetInterfaceNames(), args.GetRequestTimeout(), nil)
	if err != nil {
		logging.FromContext(ctx).Panicf("dhcp client failed: %s", err)
	}
}
