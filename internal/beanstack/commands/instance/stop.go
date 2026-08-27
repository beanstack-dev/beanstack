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

var StopCommandOptions struct {
	Identifier string
}

func StopCommand() *cli.Command {
	return &cli.Command{
		Name:    "stop",
		Usage:   "stop an instance",
		Action:  stopCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &StopCommandOptions.Identifier,
				UsageText:   "identifier of the instance to stop",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func stopCmd(ctx context.Context, cmd *cli.Command) error {
	if StopCommandOptions.Identifier == "" {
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
	_, err = client.StopInstance(ctx, &northbound.StopInstanceRequest{
		Identifier: StopCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound stop instance endpoint: %w", err)
	}

	return nil
}
