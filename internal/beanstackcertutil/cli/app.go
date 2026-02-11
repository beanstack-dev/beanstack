package cli

import (
	"beanstack/internal/beanstackcertutil/commands/certificate"

	"github.com/urfave/cli/v3"
)

func NewApp() *cli.Command {
	return &cli.Command{
		Name:        "beanstack-cert-util",
		Usage:       "Beanstack internal tool for certificate management",
		Description: `beanstack-cert-util is a tool for managing certificates used by Beanstack.`,

		Commands: []*cli.Command{
			certificate.Command(),
		},
	}
}
