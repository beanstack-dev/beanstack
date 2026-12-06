package volume

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Volumes []Item `json:"volumes" yaml:"volumes"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "Pool", "Size", "Content", "Status", "Attached To"})

	for _, volume := range l.Volumes {
		tw.AppendRow(table.Row{
			volume.ID,
			volume.Name,
			volume.Pool,
			volume.Size,
			volume.Content,
			volume.Status,
			volume.AttachedInstanceCell(),
		})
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

func volumeItemOfListResponse(resp *northbound.ListVolumesResponse) (Item, error) {
	content, err := formatVolumeContent(resp.GetContent())
	if err != nil {
		return Item{}, err
	}

	status, err := formatVolumeStatus(resp.GetStatus())
	if err != nil {
		return Item{}, err
	}

	return Item{
		ID:               resp.GetId(),
		Name:             resp.GetName(),
		Pool:             resp.GetPool(),
		Size:             humanize.IBytes(resp.GetSizeBytes()),
		SizeBytes:        resp.GetSizeBytes(),
		Content:          content,
		Status:           status,
		StatusError:      resp.StatusError,
		AttachedInstance: resp.AttachedInstance,
	}, nil
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack volumes",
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

	client := northboundconnect.NewVolumeServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListVolumes(ctx, connect.NewRequest(&northbound.ListVolumesRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list volumes endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListVolumes stream")

	listOutput := ListCommandOutput{
		Volumes: make([]Item, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		item, err := volumeItemOfListResponse(resp)
		if err != nil {
			return err
		}

		listOutput.Volumes = append(listOutput.Volumes, item)
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list volumes response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
