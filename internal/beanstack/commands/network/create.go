package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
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

type CreateOutput struct {
	Id string `json:"id" yaml:"id"`
}

func (c CreateOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID"})
	tw.AppendRow(table.Row{c.Id})

	tw.Render()
	return nil
}

func (c CreateOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (c CreateOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

var CreateCommandOptions struct {
	Id     string
	Name   string
	VlanId uint32
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new network",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the network to create (uuid format)",
				Destination: &CreateCommandOptions.Id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the network to create",
				Destination: &CreateCommandOptions.Name,
				OnlyOnce:    true,
			},
			&cli.Uint32Flag{
				Name:        "vlan",
				Usage:       "Vlan ID for the network",
				Destination: &CreateCommandOptions.VlanId,
				OnlyOnce:    true,
				Required:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewNetworkServiceClient(conn)

	createResponse, err := client.CreateNetwork(ctx, &northbound.CreateNetworkRequest{
		Id:   CreateCommandOptions.Id,
		Name: CreateCommandOptions.Name,
		Vni:  CreateCommandOptions.VlanId,
	})
	if err != nil {
		return fmt.Errorf("calling northbound create network endpoint: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}
	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
