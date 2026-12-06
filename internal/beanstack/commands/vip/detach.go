package vip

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

var DetachCommandOptions struct {
	Identifier string
	Instance   string
}

func DetachCommand() *cli.Command {
	return &cli.Command{
		Name:    "detach",
		Usage:   "detach a virtual ip from an instance, a satisfied no-op when that instance does not hold it",
		Action:  detachCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &DetachCommandOptions.Identifier,
				UsageText:   "vip to detach (id or name)",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
			&cli.StringArg{
				Name:        "instance",
				Destination: &DetachCommandOptions.Instance,
				UsageText:   "instance to detach the vip from (id or name)",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier> <instance>",
	}
}

func detachCmd(ctx context.Context, cmd *cli.Command) error {
	if DetachCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	if DetachCommandOptions.Instance == "" {
		return cliError.NewUsageError(cmd, "instance is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVipServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	_, err = client.DetachVip(ctx, connect.NewRequest(&northbound.DetachVipRequest{
		Identifier: DetachCommandOptions.Identifier,
		Instance:   DetachCommandOptions.Instance,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound detach vip endpoint: %w", err)
	}

	return nil
}
