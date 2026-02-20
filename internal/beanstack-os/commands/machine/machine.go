package machine

import (
	"beanstack/internal/beanstack-os/commands/machine/disks"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "machine",
		Usage: "get machine information about a node",
		Commands: []*cli.Command{
			disks.Command(),
		},
	}
}
