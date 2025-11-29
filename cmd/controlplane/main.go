package main

import (
	"beanstack/internal/controlplane/args"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/controlplane/northbound"
	"beanstack/internal/controlplane/southbound"
	"beanstack/internal/utils/clock"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"

	"github.com/The127/ioc"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack control plane")

	err := config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %w", err)
	}

	dc := ioc.NewDependencyCollection()

	ioc.RegisterSingleton(dc, func(dp *ioc.DependencyProvider) clock.Service {
		return clock.NewClockService()
	})

	dp := dc.BuildProvider()

	err = northbound.StartGrpc(ctx, dp, "0.0.0.0", 4546)
	fmt.Println(err)
	if err != nil {
		logging.Logger.Panicf("failed to start northbound grpc server: %s", err)
	}

	err = southbound.StartGrpc(ctx, dp, "0.0.0.0", 4547)
	fmt.Println(err)
	if err != nil {
		logging.Logger.Panicf("failed to start southbound grpc server: %s", err)
	}

	shutdown.Wait(cancel)
}
