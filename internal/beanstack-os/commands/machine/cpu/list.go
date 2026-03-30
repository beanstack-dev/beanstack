package cpu

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Cpus []ListCommandOutputItem
}

type ListCommandOutputItem struct {
	SocketId     uint32
	Model        string
	TotalCores   uint32
	TotalThreads uint32
}

func (o ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"SOCKET_ID", "MODEL", "TOTAL_CORES", "TOTAL_THREADS"})

	for _, cpu := range o.Cpus {
		tw.AppendRow(table.Row{cpu.SocketId, cpu.Model, cpu.TotalCores, cpu.TotalThreads})
	}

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
	err := yaml.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   "list cpu information about a node",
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

	cpusResponse, err := client.GetCpus(ctx, &osmanager.GetCpusRequest{})
	if err != nil {
		return fmt.Errorf("listing cpus: %w", err)
	}

	o := ListCommandOutput{}

	for _, cpu := range cpusResponse.Cpus {
		o.Cpus = append(o.Cpus, ListCommandOutputItem{
			SocketId:     cpu.SocketId,
			Model:        cpu.Model,
			TotalCores:   cpu.TotalCores,
			TotalThreads: cpu.TotalThreads,
		})
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
