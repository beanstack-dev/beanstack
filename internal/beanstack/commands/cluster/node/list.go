package node

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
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
			node.Id,
			node.MachineId,
			node.Address,
			node.NodePool,
			node.Arch,
			fmt.Sprintf("%d / %d", node.Usage.CpuCount, node.Resources.CpuCount),
			fmt.Sprintf("%s / %s", humanize.Bytes(node.Usage.RamBytes), humanize.Bytes(node.Resources.RamBytes)),
			fmt.Sprintf("%s / %s", humanize.Bytes(node.Usage.DiskBytes), humanize.Bytes(node.Resources.DiskBytes)),
		})
	}

	tw.Render()
	return nil
}

func (l ListCommandOutput) FormatJson(writer io.Writer) error {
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
	Id        string    `json:"id" yaml:"id"`
	MachineId string    `json:"machineId" yaml:"machineId"`
	Address   string    `json:"address" yaml:"address"`
	NodePool  string    `json:"nodePool" yaml:"nodePool"`
	Arch      string    `json:"arch" yaml:"arch"`
	Resources Resources `json:"resources" yaml:"resources"`
	Usage     Resources `json:"usage" yaml:"usage"`
}

type Resources struct {
	CpuCount  uint32 `json:"cpuCount" yaml:"cpuCount"`
	RamBytes  uint64 `json:"ramBytes" yaml:"ramBytes"`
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
	configManager := config.NewManager()
	_, profile, err := configManager.GetCurrentProfile()
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewClusterServiceClient(conn)

	stream, err := client.ListWorkerNodes(ctx, &northbound.ListWorkerNodesRequest{
		NodePool: ListCommandOptions.NodePool,
	})
	if err != nil {
		return fmt.Errorf("calling northbound list worker nodes endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Nodes: make([]*ListCommandOutputItem, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list worker nodes response: %w", err)
		}

		listOutput.Nodes = append(listOutput.Nodes, &ListCommandOutputItem{
			Id:        resp.GetNodeId(),
			MachineId: resp.GetMachineId(),
			Address:   resp.GetNodeHost(),
			NodePool:  resp.GetNodePool(),
			Arch:      resp.GetArch(),
			Usage: Resources{
				CpuCount:  resp.GetUsage().GetCpuCores(),
				RamBytes:  resp.GetUsage().GetRamBytes(),
				DiskBytes: resp.GetUsage().GetDiskBytes(),
			},
			Resources: Resources{
				CpuCount:  resp.GetResources().GetCpuCores(),
				RamBytes:  resp.GetResources().GetRamBytes(),
				DiskBytes: resp.GetResources().GetDiskBytes(),
			},
		})
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)
	return nil
}
