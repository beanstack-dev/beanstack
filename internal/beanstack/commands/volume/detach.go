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

var DetachCommandOptions struct {
	Volume string
}

func DetachCommand() *cli.Command {
	return &cli.Command{
		Name:    "detach",
		Usage:   "detach a volume from its instance, effective on the instance's next start",
		Action:  detachCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "volume",
				Destination: &DetachCommandOptions.Volume,
				UsageText:   "identifier of the volume to detach",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<volume>",
	}
}

func detachCmd(ctx context.Context, cmd *cli.Command) error {
	if DetachCommandOptions.Volume == "" {
		return cliError.NewUsageError(cmd, "volume is required")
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
	_, err = client.DetachVolume(ctx, &northbound.DetachVolumeRequest{
		Volume: DetachCommandOptions.Volume,
	})
	if err != nil {
		return fmt.Errorf("calling northbound detach volume endpoint: %w", err)
	}

	return nil
}
