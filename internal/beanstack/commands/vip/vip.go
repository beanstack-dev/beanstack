package vip

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "vip",
		Aliases: []string{"vips"},
		Usage:   "manage beanstack virtual ips",
		Commands: []*cli.Command{
			CreateCommand(),
			ListCommand(),
			InspectCommand(),
			DeleteCommand(),
		},
	}
}
