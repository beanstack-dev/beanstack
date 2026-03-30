package interfaces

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
	Interfaces []ListCommandInterface `json:"interfaces" yaml:"interfaces"`
}

type ListCommandInterface struct {
	Name       string   `json:"name" yaml:"name"`
	Type       string   `json:"type" yaml:"type"`
	Mtu        uint32   `json:"mtu" yaml:"mtu"`
	MacAddress string   `json:"macAddress" yaml:"macAddress"`
	Addresses  []string `json:"addresses" yaml:"addresses"`
	Up         bool     `json:"up" yaml:"up"`
}

func (o ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"NAME", "TYPE", "MTU", "MAC_ADDRESS", "ADDRESSES", "UP"})

	for _, iface := range o.Interfaces {
		tw.AppendRow(table.Row{iface.Name, iface.Type, iface.Mtu, iface.MacAddress, iface.Addresses, iface.Up})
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
		Name:        "list",
		Aliases:     []string{"ls"},
		Usage:       "List network interfaces",
		Description: "Display information about network interfaces on Beanstack machines",
		Action:      listCmd,
		Suggest:     true,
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

	response, err := client.GetNetworkInterfaces(ctx, &osmanager.GetNetworkInterfacesRequest{})
	if err != nil {
		return fmt.Errorf("listing network interfaces: %w", err)
	}

	o := ListCommandOutput{}

	for _, networkInterface := range response.Interfaces {
		o.Interfaces = append(o.Interfaces, ListCommandInterface{
			Name:       networkInterface.Name,
			Type:       networkInterface.Type,
			Mtu:        networkInterface.Mtu,
			MacAddress: networkInterface.MacAddress,
			Addresses:  networkInterface.Addresses,
			Up:         networkInterface.Up,
		})
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
