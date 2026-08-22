package instance

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "instance",
		Aliases: []string{"instances"},
		Usage:   "manage beanstack instances",
		Commands: []*cli.Command{
			CreateCommand(),
			InspectCommand(),
			StatusCommand(),
			ListCommand(),
			ConsoleCommand(),
			StopCommand(),
			StartCommand(),
			RestartCommand(),
			DeleteCommand(),
		},
	}
}
