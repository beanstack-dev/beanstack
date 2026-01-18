package profile

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "profile",
		Aliases: []string{"profiles"},
		Usage:   "manage beanstack profiles",
		Commands: []*cli.Command{
			DiscoverCommand(),
			AddCommand(),
			ListCommand(),
			RemoveCommand(),
			UseCommand(),
			CurrentCommand(),
			RenameCommand(),
			EditCommand(),
		},
	}
}
