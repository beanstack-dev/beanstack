package node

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

	"github.com/dustin/go-humanize"
)

type ListCommandOutput struct {
	Nodes []*ListCommandOutputItem `json:"nodes" yaml:"nodes"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "MACHINE ID", "ADDRESS", "NODE POOL", "ARCH", "CPU", "RAM", "DISK"})

	for _, node := range l.Nodes {
		tw.AppendRow(table.Row{
			node.ID,
			node.MachineID,
			node.Address,
			node.NodePool,
			node.Arch,
			fmt.Sprintf("%d / %d", node.Usage.CPUCount, node.Resources.CPUCount),
			fmt.Sprintf("%s / %s", humanize.Bytes(node.Usage.RAMBytes), humanize.Bytes(node.Resources.RAMBytes)),
			fmt.Sprintf("%s / %s", humanize.Bytes(node.Usage.DiskBytes), humanize.Bytes(node.Resources.DiskBytes)),
		})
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

type ListCommandOutputItem struct {
	ID        string    `json:"id" yaml:"id"`
	MachineID string    `json:"machineId" yaml:"machineId"`
	Address   string    `json:"address" yaml:"address"`
	NodePool  string    `json:"nodePool" yaml:"nodePool"`
	Arch      string    `json:"arch" yaml:"arch"`
	Resources Resources `json:"resources" yaml:"resources"`
	Usage     Resources `json:"usage" yaml:"usage"`
}

type Resources struct {
	CPUCount  uint32 `json:"cpuCount" yaml:"cpuCount"`
	RAMBytes  uint64 `json:"ramBytes" yaml:"ramBytes"`
	DiskBytes uint64 `json:"diskBytes" yaml:"diskBytes"`
}

var ListCommandOptions struct {
	NodePool string
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "list cluster nodes",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "filter by node pool",
				Destination: &ListCommandOptions.NodePool,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
		},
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

	stream, err := client.ListWorkerNodes(ctx, connect.NewRequest(&northbound.ListWorkerNodesRequest{
		NodePool: ListCommandOptions.NodePool,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound list worker nodes endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListWorkerNodes stream")

	listOutput := ListCommandOutput{
		Nodes: make([]*ListCommandOutputItem, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		listOutput.Nodes = append(listOutput.Nodes, &ListCommandOutputItem{
			ID:        resp.GetNodeId(),
			MachineID: resp.GetMachineId(),
			Address:   resp.GetNodeHost(),
			NodePool:  resp.GetNodePool(),
			Arch:      resp.GetArch(),
			Usage: Resources{
				CPUCount:  resp.GetUsage().GetCpuCores(),
				RAMBytes:  resp.GetUsage().GetRamBytes(),
				DiskBytes: resp.GetUsage().GetDiskBytes(),
			},
			Resources: Resources{
				CPUCount:  resp.GetResources().GetCpuCores(),
				RAMBytes:  resp.GetResources().GetRamBytes(),
				DiskBytes: resp.GetResources().GetDiskBytes(),
			},
		})
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list worker nodes response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
