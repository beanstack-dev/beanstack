package memory

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	TotalMemory uint64
	TotalSwap   uint64
	NumaNodes   []NumaNode
}

type NumaNode struct {
	Id   uint32   `json:"id" yaml:"id"`
	Size uint64   `json:"size" yaml:"size"`
	Cpus []uint32 `json:"cpus" yaml:"cpus"`
}

func (o ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"NUMA_NODE_ID", "SIZE", "CPUS"})

	for _, node := range o.NumaNodes {
		tw.AppendRow(table.Row{node.Id, humanize.Bytes(node.Size), node.Cpus})
	}

	tw.AppendFooter(table.Row{"TOTAL", humanize.Bytes(o.TotalMemory), ""})
	tw.AppendFooter(table.Row{"SWAP", humanize.Bytes(o.TotalSwap), ""})

	tw.Render()
	return nil
}

func (o ListCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (o ListCommandOutput) FormatYaml(writer io.Writer) error {
	encoder := yaml.NewEncoder(writer)
	err := encoder.Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   "list memory information about a node",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := grpc.NewClient(commands.GlobalFlags.GetNodeAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := osmanager.NewMachineServiceClient(conn)

	memoryResponse, err := client.GetMemory(ctx, &osmanager.GetMemoryRequest{})
	if err != nil {
		return fmt.Errorf("listing memory: %w", err)
	}

	o := ListCommandOutput{
		TotalMemory: memoryResponse.TotalBytes,
		TotalSwap:   memoryResponse.SwapBytes,
	}

	for _, numaNode := range memoryResponse.NumaNodes {
		o.NumaNodes = append(o.NumaNodes, NumaNode{
			Id:   numaNode.Id,
			Size: numaNode.TotalBytes,
			Cpus: numaNode.Cpus,
		})
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
