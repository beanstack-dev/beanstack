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

var AttachCommandOptions struct {
	Volume      string
	Instance    string
	Destination string
}

func AttachCommand() *cli.Command {
	return &cli.Command{
		Name:  "attach",
		Usage: "attach a volume to a stopped instance, effective on its next start",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "dest",
				Usage:       "mount path inside the container, required for filesystem volumes",
				Destination: &AttachCommandOptions.Destination,
				OnlyOnce:    true,
			},
		},
		Action:  attachCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "volume",
				Destination: &AttachCommandOptions.Volume,
				UsageText:   "identifier of the volume to attach",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
			&cli.StringArg{
				Name:        "instance",
				Destination: &AttachCommandOptions.Instance,
				UsageText:   "identifier of the instance to attach the volume to",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<volume> <instance>",
	}
}

func attachCmd(ctx context.Context, cmd *cli.Command) error {
	if AttachCommandOptions.Volume == "" || AttachCommandOptions.Instance == "" {
		return cliError.NewUsageError(cmd, "volume and instance are required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.AttachVolume(ctx, connect.NewRequest(&northbound.AttachVolumeRequest{
		Volume:      AttachCommandOptions.Volume,
		Instance:    AttachCommandOptions.Instance,
		Destination: AttachCommandOptions.Destination,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound attach volume endpoint: %w", err)
	}

	return nil
}
