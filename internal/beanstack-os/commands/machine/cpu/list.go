package cpu

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/beanstack-os/commands"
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
	Cpus []ListCommandOutputItem `json:"cpus" yaml:"cpus"`
}

type ListCommandOutputItem struct {
	SocketID     uint32 `json:"socketId" yaml:"socketId"`
	Model        string `json:"model" yaml:"model"`
	TotalCores   uint32 `json:"totalCores" yaml:"totalCores"`
	TotalThreads uint32 `json:"totalThreads" yaml:"totalThreads"`
}

func (o ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"SOCKET_ID", "MODEL", "TOTAL_CORES", "TOTAL_THREADS"})

	for _, cpu := range o.Cpus {
		tw.AppendRow(table.Row{cpu.SocketID, cpu.Model, cpu.TotalCores, cpu.TotalThreads})
	}

	tw.Render()

	return nil
}

func (o ListCommandOutput) FormatJSON(writer io.Writer) error {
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
	conn, err := commands.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "os manager connection")

	client := osmanagerconnect.NewMachineServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	cpusResponse, err := client.GetCpus(ctx, connect.NewRequest(&osmanager.GetCpusRequest{}))
	if err != nil {
		return fmt.Errorf("listing cpus: %w", err)
	}

	o := ListCommandOutput{}

	for _, cpu := range cpusResponse.Msg.Cpus {
		o.Cpus = append(o.Cpus, ListCommandOutputItem{
			SocketID:     cpu.SocketId,
			Model:        cpu.Model,
			TotalCores:   cpu.TotalCores,
			TotalThreads: cpu.TotalThreads,
		})
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)

	return nil
}
