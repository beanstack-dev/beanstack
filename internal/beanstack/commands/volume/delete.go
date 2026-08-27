package volume

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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

	configManager := config.NewManager()
	_, profile, err := configManager.GetCurrentProfile()
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewVolumeServiceClient(conn)
	_, err = client.DeleteVolume(ctx, &northbound.DeleteVolumeRequest{
		Identifier: DeleteCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound delete volume endpoint: %w", err)
	}

	return nil
}
