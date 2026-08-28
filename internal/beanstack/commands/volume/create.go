package volume

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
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

type CreateOutput struct {
	Id string `json:"id" yaml:"id"`
}

func (c CreateOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID"})
	tw.AppendRow(table.Row{c.Id})

	tw.Render()
	return nil
}

func (c CreateOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (c CreateOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(c)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

var CreateCommandOptions struct {
	Id      string
	Name    string
	Pool    string
	Size    string
	Content string
	Node    string
	Serial  string
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new volume",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the volume to create (uuid format)",
				Destination: &CreateCommandOptions.Id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the volume to create",
				Destination: &CreateCommandOptions.Name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "pool",
				Usage:       "pool to create the volume in (name or id)",
				Destination: &CreateCommandOptions.Pool,
				OnlyOnce:    true,
				Required:    true,
			},
			&cli.StringFlag{
				Name:        "size",
				Usage:       "size of the volume, specify like 512Mi or 10Gi (block volumes need 4096-aligned sizes, which decimal units like 10G are not)",
				Destination: &CreateCommandOptions.Size,
				OnlyOnce:    true,
				Required:    true,
				Validator: func(s string) error {
					_, err := humanize.ParseBytes(s)
					if err != nil {
						return fmt.Errorf("invalid size %q, specify like 512Mi or 10Gi", s)
					}
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "content",
				Usage:       "what the volume holds: block (a raw disk for vms and microvms) or filesystem (a mounted directory for containers)",
				Destination: &CreateCommandOptions.Content,
				OnlyOnce:    true,
				Required:    true,
				Validator: func(s string) error {
					_, err := getContent(s)
					if err != nil {
						return err
					}
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "node",
				Usage:       "node to place the volume on (name or id), only valid for nodelocal pools",
				DefaultText: "the only node, when the cluster has exactly one",
				Destination: &CreateCommandOptions.Node,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "serial",
				Usage:       "serial the guest sees for this volume, at most 20 bytes (virtio-blk limit)",
				DefaultText: "derived from the volume id",
				Destination: &CreateCommandOptions.Serial,
				OnlyOnce:    true,
				Validator: func(s string) error {
					if len(s) > 20 {
						return fmt.Errorf("serial %q is longer than 20 bytes, the virtio-blk limit", s)
					}
					return nil
				},
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func getContent(name string) (types.VolumeContent, error) {
	switch name {
	case "block":
		return types.VolumeContent_VolumeContentBlock, nil
	case "filesystem":
		return types.VolumeContent_VolumeContentFilesystem, nil
	default:
		return 0, fmt.Errorf("unknown content %q, expected block or filesystem", name)
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	content, err := getContent(CreateCommandOptions.Content)
	if err != nil {
		return err
	}

	sizeBytes, err := humanize.ParseBytes(CreateCommandOptions.Size)
	if err != nil {
		return fmt.Errorf("parsing size: %w", err)
	}

	req := &northbound.CreateVolumeRequest{
		Id:        CreateCommandOptions.Id,
		Name:      CreateCommandOptions.Name,
		Pool:      CreateCommandOptions.Pool,
		SizeBytes: sizeBytes,
		Content:   content,
		Node:      CreateCommandOptions.Node,
		Serial:    CreateCommandOptions.Serial,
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

	createResponse, err := client.CreateVolume(ctx, req)
	if err != nil {
		return fmt.Errorf("calling northbound create volume endpoint: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}
	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
