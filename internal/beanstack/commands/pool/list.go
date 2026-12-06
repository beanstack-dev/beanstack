package pool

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

type ListCommandOutput struct {
	Pools []Item `json:"pools" yaml:"pools"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "Driver", "Scope", "Status", "Status Error"})

	for _, pool := range l.Pools {
		tw.AppendRow(table.Row{pool.ID, pool.Name, pool.DriverCell(), pool.Scope, pool.Status, pool.StatusErrorCell()})
	}

	tw.Render()

	return nil
}

func (l ListCommandOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (l ListCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack storage pools",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewPoolServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListPools(ctx, connect.NewRequest(&northbound.ListPoolsRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list pools endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListPools stream")

	listOutput := ListCommandOutput{
		Pools: make([]Item, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		item, err := poolItemOfListResponse(resp)
		if err != nil {
			return err
		}

		listOutput.Pools = append(listOutput.Pools, item)
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list pools response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
