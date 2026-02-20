package component

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/cliError"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Components []ListCommandComponent `json:"components" yaml:"components"`
}

type ListCommandComponent struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
	Version     string `json:"version" yaml:"version"`
	Size        int64  `json:"size" yaml:"size"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"NAME", "DESCRIPTION", "VERSION", "SIZE", "ENABLED"})

	for _, component := range l.Components {
		var size string
		if component.Size >= 0 {
			size = humanize.Bytes(uint64(component.Size))
		} else {
			size = "unknown"
		}

		tw.AppendRow([]any{component.Name, component.Description, component.Version, size, component.Enabled})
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

var ListCommandOptions struct {
	NodeAddress string
	NodePort    int
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:  "list",
		Usage: "list components",
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:        "port",
				Usage:       "port to use for api communication",
				Destination: &ListCommandOptions.NodePort,
				Value:       5466,
			},
		},
		Action: listCmd,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "node-address",
				Destination: &ListCommandOptions.NodeAddress,
				UsageText:   "address of the node to bootstrap",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<node-address>",
		Suggest:   true,
	}
}

func listCmd(ctx context.Context, cmd *cli.Command) error {
	if ListCommandOptions.NodeAddress == "" {
		return cliError.NewUsageError(cmd, "node-address must be specified")
	}

	address := fmt.Sprintf("%s:%d", ListCommandOptions.NodeAddress, ListCommandOptions.NodePort)

	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := osmanager.NewComponentServiceClient(conn)

	componentsResponse, err := client.ListInstalledComponents(ctx, &osmanager.ListInstalledComponentsRequest{})
	if err != nil {
		return fmt.Errorf("listing components: %w", err)
	}

	o := ListCommandOutput{}

	for _, component := range componentsResponse.Components {
		o.Components = append(o.Components, ListCommandComponent{
			Name:        component.Name,
			Description: component.Description,
			Version:     component.Version,
			Size:        component.Size,
			Enabled:     component.Enabled,
		})
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
