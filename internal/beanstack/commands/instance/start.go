package instance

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

var StartCommandOptions struct {
	Identifier string
}

func StartCommand() *cli.Command {
	return &cli.Command{
		Name:    "start",
		Usage:   "start an instance",
		Action:  startCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &StartCommandOptions.Identifier,
				UsageText:   "identifier of the instance to start",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func startCmd(ctx context.Context, cmd *cli.Command) error {
	if StartCommandOptions.Identifier == "" {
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

	client := northbound.NewInstanceServiceClient(conn)
	_, err = client.StartInstance(ctx, &northbound.StartInstanceRequest{
		Identifier: StartCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound start instance endpoint: %w", err)
	}

	return nil
}
