package nodepool

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "node-pool",
		Aliases: []string{"node-pools"},
		Usage:   "manage the cluster's node pools",
		Commands: []*cli.Command{
			ListCommand(),
		},
	}
}
