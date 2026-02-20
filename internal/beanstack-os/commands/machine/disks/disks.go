package disks

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:  "disks",
		Usage: "manage disks on a node",
		Commands: []*cli.Command{
			ListCommand(),
		},
	}
}
