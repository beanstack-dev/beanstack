package cpu

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "cpu",
		Aliases: []string{"cpus"},
		Usage:   "get cpu information about a node",
		Commands: []*cli.Command{
			ListCommand(),
		},
	}
}
