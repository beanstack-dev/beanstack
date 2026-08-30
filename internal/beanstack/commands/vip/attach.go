package vip

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/cliError"
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

var AttachCommandOptions struct {
	Identifier string
	Instance   string
	Network    string
	Take       bool
}

func AttachCommand() *cli.Command {
	return &cli.Command{
		Name:    "attach",
		Usage:   "attach a virtual ip to an instance; effective immediately on a running instance, on next start otherwise",
		Action:  attachCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &AttachCommandOptions.Identifier,
				UsageText:   "vip to attach (id or name)",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
			&cli.StringArg{
				Name:        "instance",
				Destination: &AttachCommandOptions.Instance,
				UsageText:   "instance to attach the vip to (id or name)",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier> <instance>",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "network",
				Usage:       "external vips only: which of the instance's networks to attach on (id or name), needed when the instance has more than one; rejected for network-bound vips",
				Destination: &AttachCommandOptions.Network,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "take",
				Usage:       "take the vip over from its current holder instead of refusing; the holder loses it immediately",
				Destination: &AttachCommandOptions.Take,
				OnlyOnce:    true,
			},
		},
	}
}

func attachCmd(ctx context.Context, cmd *cli.Command) error {
	if AttachCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}
	if AttachCommandOptions.Instance == "" {
		return cliError.NewUsageError(cmd, "instance is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewVipServiceClient(conn)
	resp, err := client.AttachVip(ctx, &northbound.AttachVipRequest{
		Identifier: AttachCommandOptions.Identifier,
		Instance:   AttachCommandOptions.Instance,
		Network:    AttachCommandOptions.Network,
		Take:       AttachCommandOptions.Take,
	})
	if err != nil {
		return fmt.Errorf("calling northbound attach vip endpoint: %w", err)
	}

	if resp.GetPreviousHolderInstanceId() != "" {
		fmt.Printf("taken over from instance %s\n", resp.GetPreviousHolderInstanceId())
	}

	return nil
}
