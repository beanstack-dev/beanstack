package profile

import (
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var EditCommandOptions struct {
	Name     string
	Endpoint string
}

func EditCommand() *cli.Command {
	return &cli.Command{
		Name:  "edit",
		Usage: "edit a beanstack profile",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "endpoint",
				Usage:       "beanstack control plane endpoint",
				Destination: &EditCommandOptions.Endpoint,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
		},
		Action:  editCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "name",
				Destination: &EditCommandOptions.Name,
				UsageText:   "name of the profile to edit",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<name>",
	}
}

func editCmd(ctx context.Context, cmd *cli.Command) error {
	if EditCommandOptions.Name == "" {
		return cliError.NewUsageError(cmd, "name is required")
	}

	if EditCommandOptions.Endpoint == "" {
		return cliError.NewUsageError(cmd, "nothing to edit, provide --endpoint")
	}

	configManager := config.NewManager()

	profile, ok := configManager.GetProfile(EditCommandOptions.Name)
	if !ok {
		return fmt.Errorf("profile %q not found", EditCommandOptions.Name)
	}

	logging.FromContext(ctx).Debugf("updating endpoint for profile %q to %q", EditCommandOptions.Name, EditCommandOptions.Endpoint)
	profile.Endpoint = config.NormalizeEndpoint(EditCommandOptions.Endpoint)

	err := configManager.AddProfile(EditCommandOptions.Name, profile, true)
	if err != nil {
		return fmt.Errorf("updating profile: %w", err)
	}

	logging.FromContext(ctx).Debugf("updated profile %q", EditCommandOptions.Name)

	return nil
}
