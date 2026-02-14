package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/cliError"
	"beanstack/internal/beanstack/config"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var GetCommandOptions struct {
	Identifier string
}

func GetCommand() *cli.Command {
	return &cli.Command{
		Name:    "get",
		Usage:   "get instance details",
		Action:  getCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &GetCommandOptions.Identifier,
				UsageText:   "identifier of the instance to get",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func getCmd(ctx context.Context, cmd *cli.Command) error {
	if GetCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewInstanceServiceClient(conn)
	instance, err := client.GetInstance(ctx, &northbound.GetInstanceRequest{
		Identifier: GetCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound get instance endpoint: %w", err)
	}

	// TODO: proper output formatting
	fmt.Println(instance)

	return nil
}
