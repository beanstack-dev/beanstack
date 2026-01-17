package profile

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:  "profile",
		Usage: "manage beanstack profiles",

		Commands: []*cli.Command{
			AddCommand(),
			ListCommand(),
			RemoveCommand(),
			UseCommand(),
			CurrentCommand(),
		},
	}
}
