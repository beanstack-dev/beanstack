package os

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/beanstack-os/commands"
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

type InfoCommandOutput struct {
	OsVersion string `json:"osVersion" yaml:"osVersion"`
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

func (i InfoCommandOutput) FormatJSON(writer io.Writer) error {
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
	conn, err := commands.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "os manager connection")

	client := osmanagerconnect.NewOsServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	osInfoResponse, err := client.GetOsInfo(ctx, connect.NewRequest(&osmanager.GetOsInfoRequest{}))
	if err != nil {
		return fmt.Errorf("getting os info: %w", err)
	}

	o := InfoCommandOutput{
		OsVersion: osInfoResponse.Msg.Version,
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)

	return nil
}
