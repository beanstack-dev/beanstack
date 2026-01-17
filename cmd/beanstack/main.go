package main

import (
	"beanstack/internal/beanstack/cli"
	"beanstack/internal/shared/logging"
	"context"
	"os"
)

func main() {
	ctx := context.Background()

	productionLogging := os.Getenv("BEANSTACK_CLI_DEBUG") != "true"
	logging.Init(productionLogging)

	app := cli.NewApp()

	err := app.Run(ctx, os.Args)
	if err != nil {
		logging.Logger.Fatal(err)
	}
}
