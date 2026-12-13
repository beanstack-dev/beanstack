package compose

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/commands/instance"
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

var PsCommandOptions struct {
	FilePath string
	Project  string
}

type PsOutput struct {
	Services []PsOutputItem `json:"services" yaml:"services"`
}

type PsOutputItem struct {
	Service  string `json:"service" yaml:"service"`
	Instance string `json:"instance" yaml:"instance"`
	State    string `json:"state" yaml:"state"`
}

func (p PsOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"Service", "Instance", "State"})

	for _, item := range p.Services {
		tw.AppendRow(table.Row{item.Service, item.Instance, item.State})
	}

	tw.Render()

	return nil
}

func (p PsOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(p)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (p PsOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(p)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func PsCommand() *cli.Command {
	return &cli.Command{
		Name:  "ps",
		Usage: "show the state of a compose project's services",
		Flags: []cli.Flag{
			fileFlag(&PsCommandOptions.FilePath),
			projectFlag(&PsCommandOptions.Project),
		},
		Action:  psCmd,
		Suggest: true,
	}
}

func psCmd(ctx context.Context, _ *cli.Command) error {
	project, err := loadProject(PsCommandOptions.FilePath, PsCommandOptions.Project)
	if err != nil {
		return err
	}

	order, err := project.ServiceOrder()
	if err != nil {
		return err
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	psOutput := PsOutput{Services: make([]PsOutputItem, 0, len(order))}

	for _, serviceName := range order {
		instanceName := project.InstanceName(serviceName)

		item := PsOutputItem{Service: serviceName, Instance: instanceName}

		status, err := client.GetStatus(ctx, connect.NewRequest(&northbound.GetStatusRequest{Identifier: instanceName}))
		switch {
		case isNotFound(err):
			item.State = "absent"

		case err != nil:
			return fmt.Errorf("getting status of %s: %w", instanceName, err)

		default:
			state, err := instance.FormatInstanceStatus(status.Msg.GetStatus())
			if err != nil {
				return fmt.Errorf("getting status of %s: %w", instanceName, err)
			}

			item.State = state
		}

		psOutput.Services = append(psOutput.Services, item)
	}

	output.WriteOutput(psOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
