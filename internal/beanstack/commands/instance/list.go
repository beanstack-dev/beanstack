package instance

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
)

type ListCommandOutput struct {
	Instances []*ListCommandOutputItem `json:"instances" yaml:"instances"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "NAME", "KIND"})

	for _, instance := range l.Instances {
		tw.AppendRow(table.Row{instance.ID, instance.Name, instance.Kind})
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
	ID   string `json:"id" yaml:"id"`
	Name string `json:"name" yaml:"name"`
	Kind string `json:"kind" yaml:"kind"`
}

var ListCommandOptions struct {
	TypeFilter string
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "list instances",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "type",
				Usage:       "filter instances by kind: vm, container, microvm",
				Destination: &ListCommandOptions.TypeFilter,
				Config: cli.StringConfig{
					TrimSpace: true,
				},
				OnlyOnce: true,
				Validator: func(s string) error {
					err := validateInstanceKind(s)
					if err != nil {
						return err
					}

					return nil
				},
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

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListInstances(ctx, connect.NewRequest(&northbound.ListInstanceRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list instances endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListInstances stream")

	listOutput := ListCommandOutput{
		Instances: make([]*ListCommandOutputItem, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		if ListCommandOptions.TypeFilter != "" && resp.GetKind() != ListCommandOptions.TypeFilter {
			continue
		}

		listOutput.Instances = append(listOutput.Instances, &ListCommandOutputItem{
			ID:   resp.GetInstanceId(),
			Name: resp.GetName(),
			Kind: resp.GetKind(),
		})
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list instances response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
