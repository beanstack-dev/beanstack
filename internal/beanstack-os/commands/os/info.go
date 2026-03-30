package os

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

type InfoCommandOutput struct {
	OsVersion string `json:"os_version" yaml:"os_version"`
}

func (i InfoCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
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

func InfoCommand() *cli.Command {
	return &cli.Command{
		Name:    "info",
		Usage:   "show information about the os",
		Action:  infoCmd,
		Suggest: true,
	}
}

func infoCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := grpc.NewClient(commands.GlobalFlags.GetNodeAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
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
