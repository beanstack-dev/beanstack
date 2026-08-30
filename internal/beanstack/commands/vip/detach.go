package vip

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var DetachCommandOptions struct {
	Identifier string
}

func DetachCommand() *cli.Command {
	return &cli.Command{
		Name:    "detach",
		Usage:   "detach a virtual ip from its holder, a no-op when it has none",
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
		},
		ArgsUsage: "<identifier>",
	}
}

func detachCmd(ctx context.Context, cmd *cli.Command) error {
	if DetachCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewVipServiceClient(conn)
	_, err = client.DetachVip(ctx, &northbound.DetachVipRequest{
		Identifier: DetachCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound detach vip endpoint: %w", err)
	}

	return nil
}
