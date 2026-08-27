package instance

import (
	"beanstack/specs"
	"fmt"

	"github.com/urfave/cli/v3"
)

func validateInstanceKind(kind string) error {
	switch specs.InstanceKind(kind) {
	case specs.InstanceKindVM, specs.InstanceKindContainer, specs.InstanceKindMicroVM:
		return nil
	default:
		return fmt.Errorf("unknown instance kind %q, expected vm, container or microvm", kind)
	}
}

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
