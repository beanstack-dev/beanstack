package volume

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var DeleteCommandOptions struct {
	Identifier string
}

func DeleteCommand() *cli.Command {
	return &cli.Command{
		Name:    "delete",
		Usage:   "delete a volume",
		Action:  deleteCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &DeleteCommandOptions.Identifier,
				UsageText:   "identifier of the volume to delete",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func deleteCmd(ctx context.Context, cmd *cli.Command) error {
	if DeleteCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northbound.NewVolumeServiceClient(conn)

	_, err = client.DeleteVolume(ctx, &northbound.DeleteVolumeRequest{
		Identifier: DeleteCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound delete volume endpoint: %w", err)
	}

	return nil
}
