package profile

import (
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var RemoveCommandOptions struct {
	Name string
}

func RemoveCommand() *cli.Command {
	return &cli.Command{
		Name:    "remove",
		Usage:   "remove a beanstack profile",
		Action:  removeCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "name",
				Destination: &RemoveCommandOptions.Name,
				UsageText:   "name of the profile to remove",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<name>",
	}
}

func removeCmd(ctx context.Context, cmd *cli.Command) error {
	if RemoveCommandOptions.Name == "" {
		return cliError.NewUsageError(cmd, "name is required")
	}

	configManager := config.NewManager()

	logging.FromContext(ctx).Debugf("removing profile %q", RemoveCommandOptions.Name)

	err := configManager.RemoveProfile(RemoveCommandOptions.Name)
	if err != nil {
		return fmt.Errorf("removing profile: %w", err)
	}

	logging.FromContext(ctx).Debugf("removed profile %q", RemoveCommandOptions.Name)

	return nil
}
