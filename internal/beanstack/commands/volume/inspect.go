package volume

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

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type InspectCommandOutput struct {
	VolumeItem
}

func (i InspectCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"Field", "Value"})
	tw.AppendRow(table.Row{"ID", i.Id})
	tw.AppendRow(table.Row{"Name", i.Name})
	tw.AppendRow(table.Row{"Serial", i.Serial})
	tw.AppendRow(table.Row{"Pool", i.Pool})
	tw.AppendRow(table.Row{"Pool ID", i.PoolId})
	tw.AppendRow(table.Row{"Node ID", i.NodeIdCell()})
	tw.AppendRow(table.Row{"Size", i.Size})
	tw.AppendRow(table.Row{"Content", i.Content})
	tw.AppendRow(table.Row{"Status", i.Status})
	tw.AppendRow(table.Row{"Status Error", i.StatusErrorCell()})
	tw.AppendRow(table.Row{"Attached To", i.AttachedInstanceCell()})
	tw.AppendRow(table.Row{"Attached Instance ID", i.AttachedInstanceIdCell()})
	tw.AppendRow(table.Row{"Destination", i.DestinationCell()})

	tw.Render()
	return nil
}

func (i InspectCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i.VolumeItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (i InspectCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i.VolumeItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func volumeItemOfInspectResponse(resp *northbound.InspectVolumeResponse) (VolumeItem, error) {
	content, err := formatVolumeContent(resp.GetContent())
	if err != nil {
		return VolumeItem{}, err
	}

	status, err := formatVolumeStatus(resp.GetStatus())
	if err != nil {
		return VolumeItem{}, err
	}

	return VolumeItem{
		Id:                 resp.GetId(),
		Name:               resp.GetName(),
		Serial:             resp.GetSerial(),
		PoolId:             resp.GetPoolId(),
		Pool:               resp.GetPool(),
		NodeId:             resp.NodeId,
		Size:               humanize.IBytes(resp.GetSizeBytes()),
		SizeBytes:          resp.GetSizeBytes(),
		Content:            content,
		Status:             status,
		StatusError:        resp.StatusError,
		AttachedInstanceId: resp.AttachedInstanceId,
		AttachedInstance:   resp.AttachedInstance,
		Destination:        resp.Destination,
	}, nil
}

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:      "inspect",
		Usage:     "show a beanstack volume",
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

	client := northbound.NewVolumeServiceClient(conn)
	resp, err := client.InspectVolume(ctx, &northbound.InspectVolumeRequest{Identifier: identifier})
	if err != nil {
		return fmt.Errorf("calling northbound inspect volume endpoint: %w", err)
	}

	item, err := volumeItemOfInspectResponse(resp)
	if err != nil {
		return err
	}

	output.WriteOutput(InspectCommandOutput{VolumeItem: item}, commands.GlobalFlags.OutputFormat)
	return nil
}
