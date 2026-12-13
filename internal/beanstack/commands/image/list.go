package image

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"beanstack/internal/utils/pointer"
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

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list images",
		Action:  listCmd,
		Suggest: true,
	}
}

type ListCommandOutput struct {
	Images []ListCommandOutputItem `json:"images" yaml:"images"`
}

func formatImageType(imageType northbound.ImageType) (string, error) {
	switch imageType {
	case northbound.ImageType_IMAGE_TYPE_VM:
		return "vm", nil
	case northbound.ImageType_IMAGE_TYPE_MICROVM_ROOTFS:
		return "rootfs", nil
	case northbound.ImageType_IMAGE_TYPE_MICROVM_KERNEL:
		return "kernel", nil
	case northbound.ImageType_IMAGE_TYPE_CONTAINER:
		return "oci", nil
	default:
		return "", fmt.Errorf("unknown image type: %s", imageType)
	}
}

func formatInitMode(initMode types.InitMode) (string, error) {
	switch initMode {
	case types.InitMode_INIT_MODE_IMAGE:
		return "image", nil
	case types.InitMode_INIT_MODE_BEANSTACK:
		return "beanstack", nil
	default:
		return "", fmt.Errorf("unknown init mode: %s", initMode)
	}
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"TYPE", "NAME", "DESCRIPTION", "SHA256", "SIZE", "INIT MODE"})

	for _, image := range l.Images {
		tw.AppendRow(table.Row{image.Type, pointer.DerefOrZero(image.Name), pointer.DerefOrZero(image.Description), image.Sha256, humanize.IBytes(image.Size), image.InitMode})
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
	Type        string  `json:"type" yaml:"type"`
	Name        *string `json:"name,omitempty" yaml:"name,omitempty"`
	Description *string `json:"description,omitempty" yaml:"description,omitempty"`
	Sha256      string  `json:"sha256" yaml:"sha256"`
	Size        uint64  `json:"size" yaml:"size"`
	InitMode    string  `json:"initMode" yaml:"initMode"`
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewImagesServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	response, err := client.ListImages(ctx, connect.NewRequest(&northbound.ListImagesRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list images endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Images: make([]ListCommandOutputItem, 0),
	}

	for _, image := range response.Msg.GetImages() {
		imageType, err := formatImageType(image.GetType())
		if err != nil {
			return err
		}

		initMode, err := formatInitMode(image.GetInitMode())
		if err != nil {
			return err
		}

		listOutput.Images = append(listOutput.Images, ListCommandOutputItem{
			Type:        imageType,
			Name:        image.Name,
			Description: image.Description,
			Sha256:      image.GetSha256(),
			Size:        image.GetSize(),
			InitMode:    initMode,
		})
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
