package cluster

import (
	"beanstack/internal/beanstack/commands/cluster/node"
	"beanstack/internal/beanstack/commands/cluster/nodepool"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "cluster",
		Usage: "manage the current beanstack cluster",
		Commands: []*cli.Command{
			node.Command(),
			nodepool.Command(),
			SQLCommand(),
		},
	}
}
