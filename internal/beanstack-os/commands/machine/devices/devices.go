package devices

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "devices",
		Aliases: []string{"dev"},
		Usage:   "manage devices on a node",
		Commands: []*cli.Command{
			ListCommand(),
		},
	}
}
