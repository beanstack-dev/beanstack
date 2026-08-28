package pool

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "pool",
		Aliases: []string{"pools"},
		Usage:   "manage beanstack storage pools",
		Commands: []*cli.Command{
			CreateCommand(),
			ListCommand(),
			InspectCommand(),
			DeleteCommand(),
		},
	}
}
