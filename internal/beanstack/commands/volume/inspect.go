package volume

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
	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type InspectCommandOutput struct {
	Item
}

func (i InspectCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"Field", "Value"})
	tw.AppendRow(table.Row{"ID", i.ID})
	tw.AppendRow(table.Row{"Name", i.Name})
	tw.AppendRow(table.Row{"Serial", i.Serial})
	tw.AppendRow(table.Row{"Pool", i.Pool})
	tw.AppendRow(table.Row{"Pool ID", i.PoolID})
	tw.AppendRow(table.Row{"Node ID", i.NodeIDCell()})
	tw.AppendRow(table.Row{"Size", i.Size})
	tw.AppendRow(table.Row{"Content", i.Content})
	tw.AppendRow(table.Row{"Status", i.Status})
	tw.AppendRow(table.Row{"Status Error", i.StatusErrorCell()})
	tw.AppendRow(table.Row{"Attached To", i.AttachedInstanceCell()})
	tw.AppendRow(table.Row{"Attached Instance ID", i.AttachedInstanceIDCell()})
	tw.AppendRow(table.Row{"Destination", i.DestinationCell()})

	tw.Render()

	return nil
}

func (i InspectCommandOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i.Item)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (i InspectCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i.Item)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func volumeItemOfInspectResponse(resp *northbound.InspectVolumeResponse) (Item, error) {
	content, err := formatVolumeContent(resp.GetContent())
	if err != nil {
		return Item{}, err
	}

	status, err := formatVolumeStatus(resp.GetStatus())
	if err != nil {
		return Item{}, err
	}

	return Item{
		ID:                 resp.GetId(),
		Name:               resp.GetName(),
		Serial:             resp.GetSerial(),
		PoolID:             resp.GetPoolId(),
		Pool:               resp.GetPool(),
		NodeID:             resp.NodeId,
		Size:               humanize.IBytes(resp.GetSizeBytes()),
		SizeBytes:          resp.GetSizeBytes(),
		Content:            content,
		Status:             status,
		StatusError:        resp.StatusError,
		AttachedInstanceID: resp.AttachedInstanceId,
		AttachedInstance:   resp.AttachedInstance,
		Destination:        resp.Destination,
	}, nil
}

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:      "inspect",
		Usage:     "show a beanstack volume",
		ArgsUsage: "<identifier>",
		Action:    inspectCmd,
		Suggest:   true,
	}
}

func inspectCmd(ctx context.Context, cmd *cli.Command) error {
	identifier := cmd.Args().First()
	if identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := client.InspectVolume(ctx, connect.NewRequest(&northbound.InspectVolumeRequest{Identifier: identifier}))
	if err != nil {
		return fmt.Errorf("calling northbound inspect volume endpoint: %w", err)
	}

	item, err := volumeItemOfInspectResponse(resp.Msg)
	if err != nil {
		return err
	}

	output.WriteOutput(InspectCommandOutput{Item: item}, commands.GlobalFlags.OutputFormat)

	return nil
}
