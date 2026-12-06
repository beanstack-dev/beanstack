package network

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

var DeleteCommandOptions struct {
	Identifier string
}

func DeleteCommand() *cli.Command {
	return &cli.Command{
		Name:    "delete",
		Usage:   "delete a network",
		Action:  deleteCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &DeleteCommandOptions.Identifier,
				UsageText:   "identifier of the network to delete",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func deleteCmd(ctx context.Context, cmd *cli.Command) error {
	if DeleteCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.DeleteNetwork(ctx, connect.NewRequest(&northbound.DeleteNetworkRequest{
		Identifier: DeleteCommandOptions.Identifier,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound delete network endpoint: %w", err)
	}

	return nil
}
