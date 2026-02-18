package cli

import "github.com/urfave/cli/v3"

func NewApp() *cli.Command {
	return &cli.Command{
		Name:  "beanstack-os",
		Usage: "Beanstack OS CLI",
		Description: `Beanstack OS CLI is a tool for managing Beanstack OS instances.

To enable auto completion run: 'source <(beanstack-os completion <shell>)' in your shell or add it to your shell startup file.
Supported shells are: bash, fish, pwsh and zsh.

To enable debug logging set the environment variable BEANSTACK_OS_CLI_DEBUG to "true".`,
		EnableShellCompletion: true,
		Suggest:               true,

		Flags: []cli.Flag{},

		Commands: []*cli.Command{},
	}
}
