package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var CreateCommandOptions struct {
	Id   string
	Name string
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:    "create",
		Aliases: []string{"new"},
		Usage:   "create a new network",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the network to create (uuid format)",
				Destination: &CreateCommandOptions.Id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the network to create",
				Destination: &CreateCommandOptions.Name,
				OnlyOnce:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewNetworkServiceClient(conn)

	_, err = client.CreateNetwork(ctx, &northbound.CreateNetworkRequest{
		NetworkId: CreateCommandOptions.Id,
		Name:      CreateCommandOptions.Name,
	})

	return nil
}
