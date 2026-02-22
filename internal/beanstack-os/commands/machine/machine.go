package machine

import (
	"beanstack/internal/beanstack-os/commands/machine/cpu"
	"beanstack/internal/beanstack-os/commands/machine/devices"
	"beanstack/internal/beanstack-os/commands/machine/disk"
	"beanstack/internal/beanstack-os/commands/machine/memory"
	"beanstack/internal/beanstack-os/commands/machine/network"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "machine",
		Usage: "get machine information about a node",
		Commands: []*cli.Command{
			disk.Command(),
			cpu.Command(),
			memory.Command(),
			devices.Command(),
			network.Command(),
		},
	}
}
