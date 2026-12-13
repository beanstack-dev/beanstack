package vip

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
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

type ListCommandOutput struct {
	Vips []ListCommandOutputItem `json:"vips" yaml:"vips"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "Address", "Network", "Holder", "Status"})

	for _, vip := range l.Vips {
		tw.AppendRow(table.Row{vip.ID, vip.Name, vip.Address, vip.NetworkID, vip.HolderInstanceID, vip.Status})
	}

	tw.Render()

	return nil
}

func (l ListCommandOutput) FormatJSON(writer io.Writer) error {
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

type ListCommandOutputItem struct {
	ID               string  `json:"id" yaml:"id"`
	Name             string  `json:"name" yaml:"name"`
	NetworkID        string  `json:"network_id,omitempty" yaml:"network_id,omitempty"`
	Address          string  `json:"address" yaml:"address"`
	Status           string  `json:"status" yaml:"status"`
	StatusError      *string `json:"status_error,omitempty" yaml:"status_error,omitempty"`
	HolderInstanceID string  `json:"holder_instance_id,omitempty" yaml:"holder_instance_id,omitempty"`
}

func formatVipStatus(status types.VipStatus) (string, error) {
	switch status {
	case types.VipStatus_VIP_STATUS_READY:
		return "ready", nil
	case types.VipStatus_VIP_STATUS_PENDING:
		return "pending", nil
	default:
		return "", fmt.Errorf("unknown vip status: %s", status)
	}
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack virtual ips",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewVipServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListVips(ctx, connect.NewRequest(&northbound.ListVipsRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list vips endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListVips stream")

	listOutput := ListCommandOutput{
		Vips: make([]ListCommandOutputItem, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		status, err := formatVipStatus(resp.GetStatus())
		if err != nil {
			return err
		}

		listOutput.Vips = append(listOutput.Vips, ListCommandOutputItem{
			ID:               resp.GetId(),
			Name:             resp.GetName(),
			NetworkID:        resp.GetNetworkId(),
			Address:          resp.GetAddress(),
			Status:           status,
			StatusError:      resp.StatusError,
			HolderInstanceID: resp.GetHolderInstanceId(),
		})
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list vips response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
