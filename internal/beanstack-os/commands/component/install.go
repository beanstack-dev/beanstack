package component

import (
	"context"

	"github.com/urfave/cli/v3"
)

type InstallCommandOutput struct {
}

func InstallCommand() *cli.Command {
	return &cli.Command{
		Name:    "install",
		Usage:   "install a component",
		Action:  installCmd,
		Suggest: true,
	}
}

func installCmd(_ context.Context, _ *cli.Command) error {
	// TODO: install component

	return nil
}
