package main

import (
	"beanstack/internal/beanstack/cli"
	"beanstack/internal/shared/logging"
	"context"
	"os"
)

func main() {
	ctx := context.Background()

	logging.Init(false)

	app := cli.NewApp()

	err := app.Run(ctx, os.Args)
	if err != nil {
		logging.Logger.Fatal(err)
	}
}
