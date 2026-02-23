package network

import (
	"beanstack/internal/beanstack-os/commands/machine/network/interfaces"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:        "network",
		Aliases:     []string{"networks", "net"},
		Usage:       "Manage machine network configurations",
		Description: "Commands for managing network settings of Beanstack machines",
		Commands: []*cli.Command{
			interfaces.Command(),
		},
	}
}
