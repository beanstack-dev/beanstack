package network

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "network",
		Aliases: []string{"networks"},
		Usage:   "manage beanstack networks",
		Commands: []*cli.Command{
			CreateCommand(),
			ModifyCommand(),
			ListCommand(),
			InspectCommand(),
			DeleteCommand(),
		},
	}
}
