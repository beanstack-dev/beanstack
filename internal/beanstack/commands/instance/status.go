package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/cliError"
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

type StatusOutput struct {
	CurrentState string `json:"currentState" yaml:"currentState"`
}

func (s StatusOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"CURRENT STATE"})
	tw.AppendRow(table.Row{s.CurrentState})

	tw.Render()
	return nil
}

func (s StatusOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(s)
	if err != nil {
		return fmt.Errorf("failed to encode status output to JSON: %w", err)
	}
	return nil
}

func (s StatusOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(s)
	if err != nil {
		return fmt.Errorf("failed to encode status output to YAML: %w", err)
	}
	return nil
}

var StatusCommandOptions struct {
	Identifier string
}

func StatusCommand() *cli.Command {
	return &cli.Command{
		Name:    "status",
		Usage:   "get the status of an instance",
		Action:  statusCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &StatusCommandOptions.Identifier,
				UsageText:   "identifier of the instance to get the status of",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func statusCmd(ctx context.Context, cmd *cli.Command) error {
	if StatusCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	configManager := config.NewManager()
	_, profile, err := configManager.GetCurrentProfile()
	if err != nil {
		return err
	}

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("failed to create gRPC client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewInstanceServiceClient(conn)
	response, err := client.GetStatus(ctx, &northbound.GetStatusRequest{Identifier: StatusCommandOptions.Identifier})
	if err != nil {
		return fmt.Errorf("failed to get instance status: %w", err)
	}

	o := StatusOutput{
		CurrentState: response.GetStatus().String(),
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
