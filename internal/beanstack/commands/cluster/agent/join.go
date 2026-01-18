package agent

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

var AddCommandOptions struct {
	Host     string
	NodePool string
}

func JoinCommand() *cli.Command {
	return &cli.Command{
		Name:  "join",
		Usage: "join an agent to the cluster",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "node pool of the agent to join",
				Destination: &AddCommandOptions.NodePool,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
		},
		Action:  joinCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "host",
				Destination: &AddCommandOptions.Host,
				UsageText:   "host name or ip to join",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<host>",
	}
}

func joinCmd(ctx context.Context, cmd *cli.Command) error {
	if AddCommandOptions.Host == "" {
		return cliError.NewUsageError(cmd, "host is required")
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewClusterServiceClient(conn)

	_, err = client.JoinWorkerNode(ctx, &northbound.JoinWorkerNodeRequest{
		NodeHost: AddCommandOptions.Host,
		NodePool: AddCommandOptions.NodePool,
	})
	if err != nil {
		return fmt.Errorf("calling northbound join worker node endpoint: %w", err)
	}

	return nil
}
