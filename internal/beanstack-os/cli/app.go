package cli

import (
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/beanstack-os/commands/bootstrap"
	"beanstack/internal/beanstack-os/commands/component"
	"beanstack/internal/beanstack-os/commands/machine"
	"beanstack/internal/beanstack-os/commands/os"
	"fmt"

	"github.com/urfave/cli/v3"
)

func NewApp() *cli.Command {
	return &cli.Command{
		Name:  "beanstack-os",
		Usage: "Beanstack OS CLI",
		Description: `Beanstack OS CLI is a tool for managing Beanstack OS instances.

To enable auto completion run: 'source <(beanstack-os completion <shell>)' in your shell or add it to your shell startup file.
Supported shells are: bash, fish, pwsh and zsh.

To enable debug logging set the environment variable BEANSTACK_CLI_DEBUG to "true".`,
		EnableShellCompletion: true,
		Suggest:               true,

		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "output-format",
				Usage:       "specify command output format: plain, json, yaml",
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
			&cli.StringFlag{
				Name:        "plain-style",
				Usage:       "speficy the plain format output style: ascii, block, rounded",
				Destination: &commands.GlobalFlags.PlainStyle,
				Value:       "ascii",
				Aliases:     []string{"s"},
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
				Validator: func(s string) error {
					if s != "ascii" && s != "block" && s != "rounded" {
						return fmt.Errorf("invalid plain style: %s", s)
					}

					return nil
				},
			},
			&cli.StringFlag{
				Name:        "transport",
				Usage:       "specify how to reach the node: tcp, vsock",
				Destination: &commands.GlobalFlags.Transport,
				Value:       "tcp",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
				Validator: func(s string) error {
					if s != "tcp" && s != "vsock" {
						return fmt.Errorf("invalid transport: %s", s)
					}

					return nil
				},
			},
			&cli.StringFlag{
				Name:        "host",
				Usage:       "host to connect to, or the context id of the node when the transport is vsock",
				Destination: &commands.GlobalFlags.NodeAddress,
				Required:    true,
			},
			&cli.IntFlag{
				Name:        "port",
				Usage:       "port to connect to",
				Destination: &commands.GlobalFlags.NodePort,
				Value:       5466,
			},
		},

		Commands: []*cli.Command{
			bootstrap.Command(),
			os.Command(),
			machine.Command(),
			component.Command(),
		},
	}
}
