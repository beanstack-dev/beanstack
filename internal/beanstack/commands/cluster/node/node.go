package node

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "node",
		Aliases: []string{"nodes"},
		Usage:   "manage cluster nodes",
		Commands: []*cli.Command{
			JoinCommand(),
			ListCommand(),
			HealthCommand(),
			SqlCommand(),
		},
	}
}
