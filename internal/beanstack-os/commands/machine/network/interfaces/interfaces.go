package interfaces

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:        "interfaces",
		Aliases:     []string{"if"},
		Usage:       "Manage machine network interfaces",
		Description: "Commands for managing network interfaces of Beanstack machines",
		Commands: []*cli.Command{
			ListCommand(),
		},
	}
}
