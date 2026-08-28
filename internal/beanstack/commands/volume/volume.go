package volume

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:    "volume",
		Aliases: []string{"volumes"},
		Usage:   "manage beanstack volumes",
		Commands: []*cli.Command{
			CreateCommand(),
			ListCommand(),
			InspectCommand(),
			DeleteCommand(),
			AttachCommand(),
			DetachCommand(),
		},
	}
}
