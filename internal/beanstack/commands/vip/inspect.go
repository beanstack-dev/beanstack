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
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type InspectCommandOutput struct {
	ListCommandOutputItem
}

func (i InspectCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	statusError := ""
	if i.StatusError != nil {
		statusError = *i.StatusError
	}

	tw.AppendHeader(table.Row{"Field", "Value"})
	tw.AppendRow(table.Row{"ID", i.ID})
	tw.AppendRow(table.Row{"Name", i.Name})
	tw.AppendRow(table.Row{"Address", i.Address})
	tw.AppendRow(table.Row{"Network ID", i.NetworkID})
	tw.AppendRow(table.Row{"Holder", i.HolderInstanceID})
	tw.AppendRow(table.Row{"Status", i.Status})
	tw.AppendRow(table.Row{"Status Error", statusError})

	tw.Render()

	return nil
}

func (i InspectCommandOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i.ListCommandOutputItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (i InspectCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i.ListCommandOutputItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

var InspectCommandOptions struct {
	Identifier string
}

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:    "inspect",
		Usage:   "show a beanstack virtual ip",
		Action:  inspectCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &InspectCommandOptions.Identifier,
				UsageText:   "vip to show (id or name)",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func inspectCmd(ctx context.Context, cmd *cli.Command) error {
	identifier := InspectCommandOptions.Identifier
	if identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVipServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := client.InspectVip(ctx, connect.NewRequest(&northbound.InspectVipRequest{Identifier: identifier}))
	if err != nil {
		return fmt.Errorf("calling northbound inspect vip endpoint: %w", err)
	}

	status, err := formatVipStatus(resp.Msg.GetStatus())
	if err != nil {
		return err
	}

	item := ListCommandOutputItem{
		ID:               resp.Msg.GetId(),
		Name:             resp.Msg.GetName(),
		NetworkID:        resp.Msg.GetNetworkId(),
		Address:          resp.Msg.GetAddress(),
		Status:           status,
		StatusError:      resp.Msg.StatusError,
		HolderInstanceID: resp.Msg.GetHolderInstanceId(),
	}

	output.WriteOutput(InspectCommandOutput{ListCommandOutputItem: item}, commands.GlobalFlags.OutputFormat)

	return nil
}
