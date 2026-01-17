package agent

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "agent",
		Aliases: []string{"agents"},
		Usage:   "manage the beanstack cluster agents",
		Commands: []*cli.Command{
			JoinCommand(),
			ListCommand(),
		},
	}
}
