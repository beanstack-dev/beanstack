package cluster

import (
	"beanstack/internal/beanstack/commands/cluster/agent"
	"beanstack/internal/beanstack/commands/cluster/nodepool"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "cluster",
		Usage: "manage the current beanstack cluster",
		Commands: []*cli.Command{
			agent.Command(),
			nodepool.Command(),
		},
	}
}
