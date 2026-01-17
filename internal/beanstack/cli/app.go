package cli

import (
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/commands/cluster"
	"beanstack/internal/beanstack/commands/instance"
	"beanstack/internal/beanstack/commands/network"
	"beanstack/internal/beanstack/commands/profile"
	"fmt"

	"github.com/urfave/cli/v3"
)

func NewApp() *cli.Command {
	return &cli.Command{
		Name:  "beanstack",
		Usage: "Beanstack control plane CLI",
		Description: `Beanstack is a lightweight cloud infrastructure substrate.

Set the environment variable BEANSTACK_CLI_DEBUG to "true" to enable debug logging.`,
		Suggest: true,

		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "profile",
				Usage:       "Override the currently active profile",
				Destination: &commands.GlobalFlags.Profile,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
			&cli.StringFlag{
				Name:        "output-format",
				Usage:       "Specify command output format: plain, json, yaml",
				Destination: &commands.GlobalFlags.OutputFormat,
				Value:       "plain",
				Aliases:     []string{"o"},
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
				Validator: func(s string) error {
					if s != "plain" && s != "json" && s != "yaml" {
						return fmt.Errorf("invalid output format: %s", s)
					}
					return nil
				},
			},
		},

		Commands: []*cli.Command{
			profile.Command(),
			cluster.Command(),
			network.Command(),
			instance.Command(),
		},
	}
}
