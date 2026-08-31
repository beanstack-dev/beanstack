package main

import (
	"beanstack/internal/ra"
	"beanstack/internal/ra/args"
	"beanstack/internal/shared/logging"
	"context"
	"os"
	"os/signal"
	"syscall"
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

	err = ra.Run(ctx, logging.FromContext(ctx), args.GetDevice(), args.GetPrefix())
	if err != nil {
		logging.FromContext(ctx).Panicf("router advertiser failed: %s", err)
	}
}
