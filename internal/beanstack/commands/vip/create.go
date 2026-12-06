package vip

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type CreateOutput struct {
	ID      string `json:"id" yaml:"id"`
	Address string `json:"address" yaml:"address"`
}

func (c CreateOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Address"})
	tw.AppendRow(table.Row{c.ID, c.Address})

	tw.Render()

	return nil
}

func (c CreateOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (c CreateOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

var CreateCommandOptions struct {
	Name    string
	Network string
	Address string
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:    "create",
		Usage:   "create a new virtual ip",
		Action:  createCmd,
		Suggest: true,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the vip",
				Destination: &CreateCommandOptions.Name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "network",
				Usage:       "network this vip lives on (id or name); omit for an external address beanstack does not route",
				Destination: &CreateCommandOptions.Network,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "address",
				Usage:       "IPv4 address of the vip (default: allocated from the network's subnet; required without --network)",
				Destination: &CreateCommandOptions.Address,
				OnlyOnce:    true,
			},
		},
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVipServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := client.CreateVip(ctx, connect.NewRequest(&northbound.CreateVipRequest{
		Name:    CreateCommandOptions.Name,
		Network: CreateCommandOptions.Network,
		Address: CreateCommandOptions.Address,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound create vip endpoint: %w", err)
	}

	output.WriteOutput(CreateOutput{ID: resp.Msg.GetId(), Address: resp.Msg.GetAddress()}, commands.GlobalFlags.OutputFormat)

	return nil
}
