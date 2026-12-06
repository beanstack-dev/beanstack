package volume

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/urfave/cli/v3"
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

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.DetachVolume(ctx, connect.NewRequest(&northbound.DetachVolumeRequest{
		Volume: DetachCommandOptions.Volume,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound detach volume endpoint: %w", err)
	}

	return nil
}
