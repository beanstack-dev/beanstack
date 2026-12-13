package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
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

func (s StatusOutput) FormatJSON(writer io.Writer) error {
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

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	response, err := client.GetStatus(ctx, connect.NewRequest(&northbound.GetStatusRequest{Identifier: StatusCommandOptions.Identifier}))
	if err != nil {
		return fmt.Errorf("failed to get instance status: %w", err)
	}

	currentState, err := FormatInstanceStatus(response.Msg.GetStatus())
	if err != nil {
		return err
	}

	o := StatusOutput{
		CurrentState: currentState,
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)

	return nil
}

func FormatInstanceStatus(status types.InstanceStatus) (string, error) {
	switch status {
	case types.InstanceStatus_INSTANCE_STATUS_CREATING:
		return "Creating", nil
	case types.InstanceStatus_INSTANCE_STATUS_STOPPED:
		return "Stopped", nil
	case types.InstanceStatus_INSTANCE_STATUS_RUNNING:
		return "Running", nil
	default:
		return "", fmt.Errorf("unknown instance status: %s", status)
	}
}
