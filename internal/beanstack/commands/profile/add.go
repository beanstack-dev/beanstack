package profile

import (
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var AddCommandOptions struct {
	Name     string
	Endpoint string
	Force    bool
}

func AddCommand() *cli.Command {
	return &cli.Command{
		Name:  "add",
		Usage: "add a new beanstack profile",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "endpoint",
				Usage:       "beanstack control plane endpoint",
				Required:    true,
				Destination: &AddCommandOptions.Endpoint,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
			&cli.BoolFlag{
				Name:        "force",
				Usage:       "force overwrite existing profile",
				Destination: &AddCommandOptions.Force,
				OnlyOnce:    true,
			},
		},
		Action:  addCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "name",
				Destination: &AddCommandOptions.Name,
				UsageText:   "name of the profile to add",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<name>",
	}
}

func addCmd(ctx context.Context, cmd *cli.Command) error {
	if AddCommandOptions.Name == "" {
		return cliError.NewUsageError(cmd, "name is required")
	}

	configManager := config.NewManager()

	logging.FromContext(ctx).Debugf("adding profile %q", AddCommandOptions.Name)

	err := configManager.AddProfile(AddCommandOptions.Name, config.NewProfile(AddCommandOptions.Endpoint), AddCommandOptions.Force)
	if err != nil {
		return fmt.Errorf("adding profile: %w", err)
	}

	logging.FromContext(ctx).Debugf("added profile %q", AddCommandOptions.Name)

	return nil
}
