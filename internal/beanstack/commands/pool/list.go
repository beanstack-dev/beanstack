package pool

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
	Pools []PoolItem `json:"pools" yaml:"pools"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "Driver", "Scope", "Status", "Status Error"})
	for _, pool := range l.Pools {
		tw.AppendRow(table.Row{pool.Id, pool.Name, pool.DriverCell(), pool.Scope, pool.Status, pool.StatusErrorCell()})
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

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack storage pools",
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

	client := northbound.NewPoolServiceClient(conn)
	stream, err := client.ListPools(ctx, &northbound.ListPoolsRequest{})
	if err != nil {
		return fmt.Errorf("calling northbound list pools endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Pools: make([]PoolItem, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list pools response: %w", err)
		}

		item, err := poolItemOfListResponse(resp)
		if err != nil {
			return err
		}

		listOutput.Pools = append(listOutput.Pools, item)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)
	return nil
}
