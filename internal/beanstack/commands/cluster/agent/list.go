package agent

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/output"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/dustin/go-humanize"
)

type ListCommandOutput struct {
	Agents []*ListCommandOutputItem `json:"agents" yaml:"agents"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()

	tw.AppendHeader(table.Row{"ID", "MACHINE ID", "ADDRESS", "NODE POOL", "ARCH", "CPU", "RAM", "DISK"})
	for _, agent := range l.Agents {
		tw.AppendRow(table.Row{
			agent.Id,
			agent.MachineId,
			agent.Address,
			agent.NodePool,
			agent.Arch,
			fmt.Sprintf("%d / %d", agent.Usage.CpuCount, agent.Resources.CpuCount),
			fmt.Sprintf("%s / %s", humanize.Bytes(agent.Usage.RamBytes), humanize.Bytes(agent.Resources.RamBytes)),
			fmt.Sprintf("%s / %s", humanize.Bytes(agent.Usage.DiskBytes), humanize.Bytes(agent.Resources.DiskBytes)),
		})
	}

	render := tw.Render()
	_, err := writer.Write([]byte(render))
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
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
	err := json.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

type ListCommandOutputItem struct {
	Id        string        `json:"id" yaml:"id"`
	MachineId string        `json:"machineId" yaml:"machineId"`
	Address   string        `json:"address" yaml:"address"`
	NodePool  string        `json:"nodePool" yaml:"nodePool"`
	Arch      string        `json:"arch" yaml:"arch"`
	Resources NodeResources `json:"resources" yaml:"resources"`
	Usage     NodeResources `json:"usage" yaml:"usage"`
}

type NodeResources struct {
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
		Usage: "list beanstack cluster agents",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "node pool of the agents to list",
				Destination: &ListCommandOptions.NodePool,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
			},
		},
		Action: listCmd,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewClusterServiceClient(conn)

	stream, err := client.ListWorkerNodes(ctx, &northbound.ListWorkerNodesRequest{
		NodePool: ListCommandOptions.NodePool,
	})
	if err != nil {
		return fmt.Errorf("calling northbound list worker nodes endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Agents: make([]*ListCommandOutputItem, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list worker nodes response: %w", err)
		}

		listOutput.Agents = append(listOutput.Agents, &ListCommandOutputItem{
			Id:        resp.NodeId,
			MachineId: resp.MachineId,
			Address:   resp.NodeHost,
			NodePool:  resp.NodePool,
			Arch:      resp.Arch,
			Usage: NodeResources{
				CpuCount:  resp.Usage.CpuCores,
				RamBytes:  resp.Usage.RamBytes,
				DiskBytes: resp.Usage.DiskBytes,
			},
			Resources: NodeResources{
				CpuCount:  resp.Resources.CpuCores,
				RamBytes:  resp.Resources.RamBytes,
				DiskBytes: resp.Resources.DiskBytes,
			},
		})
	}

	output.WriteOutput(listOutput)
	return nil
}
