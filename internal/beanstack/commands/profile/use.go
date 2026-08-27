package profile

import (
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var UseCommandOptions struct {
	Name string
}

func UseCommand() *cli.Command {
	return &cli.Command{
		Name:    "use",
		Usage:   "set the current beanstack profile",
		Action:  useCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "name",
				Destination: &UseCommandOptions.Name,
				UsageText:   "name of the profile to use",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<name>",
	}
}

func useCmd(ctx context.Context, cmd *cli.Command) error {
	if UseCommandOptions.Name == "" {
		return cliError.NewUsageError(cmd, "name is required")
	}

	configManager := config.NewManager()

	logging.FromContext(ctx).Debugf("setting current profile to %q", UseCommandOptions.Name)

	err := configManager.SetCurrentProfile(UseCommandOptions.Name)
	if err != nil {
		return fmt.Errorf("setting current profile: %w", err)
	}

	logging.FromContext(ctx).Debugf("current profile set to %q", UseCommandOptions.Name)

	return nil
}
