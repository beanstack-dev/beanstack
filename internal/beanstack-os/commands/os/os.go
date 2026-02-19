package os

import (
	"beanstack/internal/beanstack-os/commands/bootstrap"

	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "node",
		Usage: "manage a beanstack-os node",
		Commands: []*cli.Command{
			InfoCommand(),
		},
	}
}
