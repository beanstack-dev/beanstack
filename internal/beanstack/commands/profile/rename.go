package profile

import (
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var RenameCommandOptions struct {
	OldName string
	NewName string
}

func RenameCommand() *cli.Command {
	return &cli.Command{
		Name:    "rename",
		Usage:   "rename a beanstack profile",
		Action:  renameCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "name",
				Destination: &RenameCommandOptions.OldName,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				UsageText: "name of the profile to rename",
			},
			&cli.StringArg{
				Name:        "new-name",
				Destination: &RenameCommandOptions.NewName,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				UsageText: "new name of the profile",
			},
		},
		ArgsUsage: "<name> <new-name>",
	}
}

func renameCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()

	logging.FromContext(ctx).Debugf("renaming profile %q to %q", RenameCommandOptions.OldName, RenameCommandOptions.NewName)

	err := configManager.Rename(RenameCommandOptions.OldName, RenameCommandOptions.NewName)
	if err != nil {
		return fmt.Errorf("renaming profile: %w", err)
	}

	return nil
}
