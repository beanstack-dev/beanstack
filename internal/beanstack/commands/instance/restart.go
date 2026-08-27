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

var RestartCommandOptions struct {
	Identifier string
}

func RestartCommand() *cli.Command {
	return &cli.Command{
		Name:    "restart",
		Usage:   "restart an instance",
		Action:  restartCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &RestartCommandOptions.Identifier,
				UsageText:   "identifier of the instance to restart",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func restartCmd(ctx context.Context, cmd *cli.Command) error {
	if RestartCommandOptions.Identifier == "" {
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
	_, err = client.RestartInstance(ctx, &northbound.RestartInstanceRequest{
		Identifier: RestartCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound restart instance endpoint: %w", err)
	}

	return nil
}
