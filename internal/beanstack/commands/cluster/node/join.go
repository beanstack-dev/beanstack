package node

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

var AddCommandOptions struct {
	Host            string
	Port            int
	NodePool        string
	NodeFingerprint string
}

func JoinCommand() *cli.Command {
	return &cli.Command{
		Name:  "join",
		Usage: "join a node to the cluster",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "node pool of the node to join (created implicitly if not exists)",
				Destination: &AddCommandOptions.NodePool,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
			&cli.StringFlag{
				Name:        "node-fingerprint",
				Usage:       "verify the node with the given fingerprint (shown by the node)",
				Destination: &AddCommandOptions.NodeFingerprint,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
			&cli.IntFlag{
				Name:        "port",
				Usage:       "port of the node's beanstack bootstrap endpoint",
				Destination: &AddCommandOptions.Port,
				Value:       4549,
				OnlyOnce:    true,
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

	client := northbound.NewClusterServiceClient(conn)

	_, err = client.JoinWorkerNode(ctx, &northbound.JoinWorkerNodeRequest{
		NodeHost:        AddCommandOptions.Host,
		NodePort:        int32(AddCommandOptions.Port),
		NodePool:        AddCommandOptions.NodePool,
		NodeFingerprint: AddCommandOptions.NodeFingerprint,
	})
	if err != nil {
		return fmt.Errorf("calling northbound join worker node endpoint: %w", err)
	}

	return nil
}
