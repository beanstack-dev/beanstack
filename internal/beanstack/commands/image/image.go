package image

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "image",
		Aliases: []string{"images"},
		Usage:   "manage images",
		Commands: []*cli.Command{
			ImportCommand(),
			ListCommand(),
			DeleteCommand(),
		},
	}
}
