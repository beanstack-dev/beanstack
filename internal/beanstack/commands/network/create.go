package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var CreateCommandOptions struct {
	Identifier string
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:    "create",
		Aliases: []string{"new"},
		Usage:   "create a new network",
		Action:  createCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &CreateCommandOptions.Identifier,
				UsageText:   "name of the network to create",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	_, err := uuid.Parse(CreateCommandOptions.Identifier)
	if err != nil {
		return fmt.Errorf("invalid identifier, must be a uuid: %w", err)
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewNetworkServiceClient(conn)

	_, err = client.CreateNetwork(ctx, &northbound.CreateNetworkRequest{
		NetworkId: CreateCommandOptions.Identifier,
	})

	return nil
}
