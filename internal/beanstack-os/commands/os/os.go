package os

import (
	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "os",
		Usage: "manage beanstack-os",
		Commands: []*cli.Command{
			InfoCommand(),
		},
	}
}
