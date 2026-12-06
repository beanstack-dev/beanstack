package vip

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type AttachOutput struct {
	Taken bool `json:"taken" yaml:"taken"`
}

func (a AttachOutput) FormatPlain(writer io.Writer) error {
	if !a.Taken {
		return nil
	}

	_, err := fmt.Fprintln(writer, "taken over from its previous holder")
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}

	return nil
}

func (a AttachOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(a)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (a AttachOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(a)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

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
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVipServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := client.AttachVip(ctx, connect.NewRequest(&northbound.AttachVipRequest{
		Identifier: AttachCommandOptions.Identifier,
		Instance:   AttachCommandOptions.Instance,
		Network:    AttachCommandOptions.Network,
		Take:       AttachCommandOptions.Take,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound attach vip endpoint: %w", err)
	}

	output.WriteOutput(AttachOutput{Taken: resp.Msg.GetTaken()}, commands.GlobalFlags.OutputFormat)

	return nil
}
