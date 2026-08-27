package instance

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
	Instances []*ListCommandOutputItem `json:"instances" yaml:"instances"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "NAME", "KIND"})
	for _, instance := range l.Instances {
		tw.AppendRow(table.Row{instance.Id, instance.Name, instance.Kind})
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
	Id   string `json:"id" yaml:"id"`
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

	client := northbound.NewInstanceServiceClient(conn)
	stream, err := client.ListInstances(ctx, &northbound.ListInstanceRequest{})
	if err != nil {
		return fmt.Errorf("calling northbound list instances endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Instances: make([]*ListCommandOutputItem, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list instances response: %w", err)
		}

		if ListCommandOptions.TypeFilter != "" && resp.GetKind() != ListCommandOptions.TypeFilter {
			continue
		}

		listOutput.Instances = append(listOutput.Instances, &ListCommandOutputItem{
			Id:   resp.GetInstanceId(),
			Name: resp.GetName(),
			Kind: resp.GetKind(),
		})
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)
	return nil
}
