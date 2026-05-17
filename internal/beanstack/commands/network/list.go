package network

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
)

type ListCommandOutput struct {
	Networks []ListCommandOutputItem `json:"networks" yaml:"networks"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "VLAN"})
	for _, network := range l.Networks {
		tw.AppendRow(table.Row{network.Id, network.Name, network.VlanId})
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
	Id     string `json:"id" yaml:"id"`
	Name   string `json:"name" yaml:"name"`
	VlanId int    `json:"vlan_id" yaml:"vlan_id"`
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack networks",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewNetworkServiceClient(conn)
	stream, err := client.ListNetworks(ctx, &northbound.ListNetworksRequest{})
	if err != nil {
		return fmt.Errorf("calling northbound list networks endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Networks: make([]ListCommandOutputItem, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list networks response: %w", err)
		}

		listOutput.Networks = append(listOutput.Networks, ListCommandOutputItem{
			Id:     resp.Id,
			Name:   resp.Name,
			VlanId: int(resp.Vni),
		})
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)
	return nil
}
