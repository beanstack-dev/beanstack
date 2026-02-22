package machine

import (
	"beanstack/internal/beanstack-os/commands/machine/disks"
	"beanstack/internal/beanstack-os/commands/machine/disk"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "machine",
		Usage: "get machine information about a node",
		Commands: []*cli.Command{
			disks.Command(),
			disk.Command(),
		},
	}
}
