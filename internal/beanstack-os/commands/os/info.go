package os

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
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

type InfoCommandOutput struct {
	OsVersion string `json:"os_version" yaml:"os_version"`
}

func (i InfoCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"OS_VERSION"})
	tw.AppendRow([]interface{}{i.OsVersion})

	tw.Render()
	return nil
}

func (i InfoCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (i InfoCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

var InfoCommandOptions struct {
	NodeAddress string
	NodePort    int
}

func InfoCommand() *cli.Command {
	return &cli.Command{
		Name:  "info",
		Usage: "show information about the os",
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:        "port",
				Usage:       "port to use for api communication",
				Destination: &InfoCommandOptions.NodePort,
				Value:       5466,
			},
		},
		Action: infoCmd,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "node-address",
				Destination: &InfoCommandOptions.NodeAddress,
				UsageText:   "address of the node to bootstrap",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		Suggest: true,
	}
}

func infoCmd(ctx context.Context, cmd *cli.Command) error {
	if InfoCommandOptions.NodeAddress == "" {
		return cliError.NewUsageError(cmd, "node-address must be specified")
	}

	address := fmt.Sprintf("%s:%d", InfoCommandOptions.NodeAddress, InfoCommandOptions.NodePort)

	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := osmanager.NewOsServiceClient(conn)

	osInfoResponse, err := client.GetOsInfo(ctx, &osmanager.GetOsInfoRequest{})
	if err != nil {
		return fmt.Errorf("getting os info: %w", err)
	}

	o := InfoCommandOutput{
		OsVersion: osInfoResponse.Version,
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
