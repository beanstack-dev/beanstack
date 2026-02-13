package certificate

import "github.com/urfave/cli/v3"

func Command() *cli.Command {
	return &cli.Command{
		Name:  "certificate",
		Usage: "Certificate specific commands",
		Commands: []*cli.Command{
			GenerateCommand(),
			FingerprintCommand(),
		},
	}
}
