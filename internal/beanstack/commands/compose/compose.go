package compose

import (
	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "compose",
		Usage: "run docker-compose files on beanstack",
		Commands: []*cli.Command{
			UpCommand(),
			DownCommand(),
			PsCommand(),
		},
	}
}
