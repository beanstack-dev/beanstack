package memory

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:  "memory",
		Usage: "get memory information about a node",
		Commands: []*cli.Command{
			ListCommand(),
		},
	}
}
