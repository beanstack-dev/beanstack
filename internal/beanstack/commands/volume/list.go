package volume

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

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Volumes []VolumeItem `json:"volumes" yaml:"volumes"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "Pool", "Size", "Content", "Status", "Attached To"})
	for _, volume := range l.Volumes {
		tw.AppendRow(table.Row{
			volume.Id,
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

func volumeItemOfListResponse(resp *northbound.ListVolumesResponse) (VolumeItem, error) {
	content, err := formatVolumeContent(resp.GetContent())
	if err != nil {
		return VolumeItem{}, err
	}

	status, err := formatVolumeStatus(resp.GetStatus())
	if err != nil {
		return VolumeItem{}, err
	}

	return VolumeItem{
		Id:               resp.GetId(),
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
	stream, err := client.ListVolumes(ctx, &northbound.ListVolumesRequest{})
	if err != nil {
		return fmt.Errorf("calling northbound list volumes endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Volumes: make([]VolumeItem, 0),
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
