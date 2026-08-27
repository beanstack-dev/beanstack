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
	_, err = client.AttachVolume(ctx, &northbound.AttachVolumeRequest{
		Volume:      AttachCommandOptions.Volume,
		Instance:    AttachCommandOptions.Instance,
		Destination: AttachCommandOptions.Destination,
	})
	if err != nil {
		return fmt.Errorf("calling northbound attach volume endpoint: %w", err)
	}

	return nil
}
