package container

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "vm",
		Aliases: []string{"vms"},
		Usage:   "virtual machines specific commands",
		Commands: []*cli.Command{
			CreateCommand(),
		},
	}
}
