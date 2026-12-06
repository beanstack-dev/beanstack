package volume

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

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

	client := northbound.NewVolumeServiceClient(conn)

	stream, err := client.ListVolumes(ctx, &northbound.ListVolumesRequest{})
	if err != nil {
		return fmt.Errorf("calling northbound list volumes endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Volumes: make([]Item, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list volumes response: %w", err)
		}

		item, err := volumeItemOfListResponse(resp)
		if err != nil {
			return err
		}

		listOutput.Volumes = append(listOutput.Volumes, item)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
