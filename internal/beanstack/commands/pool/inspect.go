package pool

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

type InspectCommandOutput struct {
	PoolItem
}

func (i InspectCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"Field", "Value"})
	tw.AppendRow(table.Row{"ID", i.Id})
	tw.AppendRow(table.Row{"Name", i.Name})
	tw.AppendRow(table.Row{"Driver", i.DriverCell()})
	if i.Ceph != nil {
		tw.AppendRow(table.Row{"Ceph Owned", i.Ceph.Owned})
	}
	tw.AppendRow(table.Row{"Scope", i.Scope})
	tw.AppendRow(table.Row{"Status", i.Status})
	tw.AppendRow(table.Row{"Status Error", i.StatusErrorCell()})

	tw.Render()
	return nil
}

func (i InspectCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i.PoolItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (i InspectCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i.PoolItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:      "inspect",
		Usage:     "show a beanstack storage pool",
		ArgsUsage: "<identifier>",
		Action:    inspectCmd,
		Suggest:   true,
	}
}

func inspectCmd(ctx context.Context, cmd *cli.Command) error {
	identifier := cmd.Args().First()
	if identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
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

	client := northbound.NewPoolServiceClient(conn)
	resp, err := client.InspectPool(ctx, &northbound.InspectPoolRequest{Identifier: identifier})
	if err != nil {
		return fmt.Errorf("calling northbound inspect pool endpoint: %w", err)
	}

	item, err := poolItemOfInspectResponse(resp)
	if err != nil {
		return err
	}

	output.WriteOutput(InspectCommandOutput{PoolItem: item}, commands.GlobalFlags.OutputFormat)
	return nil
}
