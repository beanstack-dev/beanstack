package component

import (
	"beanstack/internal/utils/cliError"
	"context"

	"github.com/urfave/cli/v3"
)

type InstallCommandOutput struct {
}

var InstallCommandOptions struct {
	NodeAddress string
	NodePort    int
}

func InstallCommand() *cli.Command {
	return &cli.Command{
		Name:  "install",
		Usage: "install a component",
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:        "port",
				Usage:       "port to use for api communication",
				Destination: &ListCommandOptions.NodePort,
				Value:       5466,
			},
		},
		Action: installCmd,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "node-address",
				Destination: &InstallCommandOptions.NodeAddress,
				UsageText:   "address of the node to bootstrap",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<node-address>",
		Suggest:   true,
	}
}

func installCmd(ctx context.Context, cmd *cli.Command) error {
	if InstallCommandOptions.NodeAddress == "" {
		return cliError.NewUsageError(cmd, "node-address must be specified")
	}

	// TODO: install component

	return nil
}
