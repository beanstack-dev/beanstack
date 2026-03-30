package memory

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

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
		cpuSegments := findSegments(node.Cpus)
		formattedCpus := formatSegments(cpuSegments)
		tw.AppendRow(table.Row{node.Id, humanize.Bytes(node.Size), formattedCpus})
	}

	tw.AppendFooter(table.Row{"TOTAL", humanize.Bytes(o.TotalMemory), ""})
	tw.AppendFooter(table.Row{"SWAP", humanize.Bytes(o.TotalSwap), ""})

	tw.Render()
	return nil
}

type cpuSegment struct {
	Start uint32
	End   uint32
}

func findSegments(cpus []uint32) []cpuSegment {
	if len(cpus) == 0 {
		return nil
	}

	slices.Sort(cpus)

	var segments []cpuSegment
	currentSegment := cpuSegment{
		Start: cpus[0],
		End:   cpus[0],
	}

	for _, cpu := range cpus[1:] {
		if cpu == currentSegment.End+1 {
			currentSegment.End = cpu
		} else {
			segments = append(segments, currentSegment)
			currentSegment = cpuSegment{Start: cpu, End: cpu}
		}
	}

	segments = append(segments, currentSegment)
	return segments
}

func formatSegments(segments []cpuSegment) string {
	var formattedSegments []string
	for _, segment := range segments {
		if segment.Start == segment.End {
			formattedSegments = append(formattedSegments, fmt.Sprintf("%d", segment.Start))
		} else {
			formattedSegments = append(formattedSegments, fmt.Sprintf("%d-%d", segment.Start, segment.End))
		}
	}
	return fmt.Sprintf("[%s]", strings.Join(formattedSegments, ", "))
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
	//goland:noinspection GoUnhandledErrorResult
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
