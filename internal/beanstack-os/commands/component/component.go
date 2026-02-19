package component

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:  "components",
		Usage: "manage beanstack-os components",
		Commands: []*cli.Command{
			ListCommand(),
			InstallCommand(),
		},
	}
}
