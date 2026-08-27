package node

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
	"slices"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type HealthCommandOutput struct {
	HealthStatus string                              `json:"healthStatus" yaml:"healthStatus"`
	Services     map[string]HealthCommandServiceItem `json:"services" yaml:"services"`
}

type HealthCommandServiceItem struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (o HealthCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	names := make([]string, 0, len(o.Services))
	for name := range o.Services {
		names = append(names, name)
	}
	slices.Sort(names)

	tw.AppendHeader(table.Row{"Service", "Status"})
	for _, name := range names {
		service := o.Services[name]
		tw.AppendRow(table.Row{service.Name, service.Status})
	}
	tw.AppendFooter(table.Row{"SUMMARY", o.HealthStatus})

	tw.Render()
	return nil
}

func (o HealthCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (o HealthCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

var HealthCommandOptions struct {
	NodeId string
}

func HealthCommand() *cli.Command {
	return &cli.Command{
		Name:    "health",
		Usage:   "Get health information for a node",
		Action:  healthCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "node-id",
				Destination: &HealthCommandOptions.NodeId,
				UsageText:   "node id or machine id",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<node-id>",
	}
}

func healthCmd(ctx context.Context, cmd *cli.Command) error {
	if HealthCommandOptions.NodeId == "" {
		return cliError.NewUsageError(cmd, "node-id is required")
	}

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

	healthCheckResponse, err := client.NodeHealthCheck(ctx, &northbound.NodeHealthCheckRequest{
		NodeId: HealthCommandOptions.NodeId,
	})
	if err != nil {
		return fmt.Errorf("calling northbound node health check endpoint: %w", err)
	}

	healthOutput := HealthCommandOutput{
		HealthStatus: healthCheckResponse.GetStatus(),
		Services:     make(map[string]HealthCommandServiceItem),
	}

	for service, check := range healthCheckResponse.GetServices() {
		healthOutput.Services[service] = HealthCommandServiceItem{
			Name:   service,
			Status: check.GetStatus(),
		}
	}

	output.WriteOutput(healthOutput, commands.GlobalFlags.OutputFormat)
	return nil
}
