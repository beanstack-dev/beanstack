package nodepool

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
	NodePools []string `json:"nodePools" yaml:"nodePools"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"NAME"})

	for _, nodePool := range l.NodePools {
		tw.AppendRow(table.Row{nodePool})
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
		Usage:   "list the cluster's node pools",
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

	client := northboundconnect.NewClusterServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListNodePools(ctx, connect.NewRequest(&northbound.ListNodePoolsRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list node pools endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListNodePools stream")

	listOutput := ListCommandOutput{
		NodePools: make([]string, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		listOutput.NodePools = append(listOutput.NodePools, resp.GetName())
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list node pools response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
