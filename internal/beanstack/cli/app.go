package cli

import (
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/commands/cluster"
	"beanstack/internal/beanstack/commands/compose"
	"beanstack/internal/beanstack/commands/image"
	"beanstack/internal/beanstack/commands/instance"
	"beanstack/internal/beanstack/commands/network"
	"beanstack/internal/beanstack/commands/pool"
	"beanstack/internal/beanstack/commands/profile"
	"beanstack/internal/beanstack/commands/vip"
	"beanstack/internal/beanstack/commands/volume"
	"beanstack/internal/utils/output"

	"github.com/urfave/cli/v3"
)

func NewApp() *cli.Command {
	return &cli.Command{
		Name:  "beanstack",
		Usage: "Beanstack control plane CLI",
		Description: `Beanstack is a lightweight cloud infrastructure substrate.

To enable auto completion run: 'source <(beanstack completion <shell>)' in your shell or add it to your shell startup file.
Supported shells are: bash, fish, pwsh and zsh.

To enable debug logging set the environment variable BEANSTACK_CLI_DEBUG to "true".`,
		EnableShellCompletion: true,
		Suggest:               true,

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
					err := output.ValidateFormat(s)
					if err != nil {
						return err
					}

					return nil
				},
			},
			&cli.StringFlag{
				Name:        "plain-style",
				Usage:       "Specify the plain format output style: ascii, block, rounded",
				Destination: &commands.GlobalFlags.PlainStyle,
				Value:       "ascii",
				Aliases:     []string{"s"},
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
				Validator: func(s string) error {
					err := commands.ValidatePlainStyle(s)
					if err != nil {
						return err
					}

					return nil
				},
			},
		},

		Commands: []*cli.Command{
			profile.Command(),
			cluster.Command(),
			network.Command(),
			vip.Command(),
			pool.Command(),
			volume.Command(),
			instance.Command(),
			image.Command(),
			compose.Command(),
		},
	}
}
