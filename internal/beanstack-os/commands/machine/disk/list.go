package disk

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/list"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Disks []ListCommandDiskItem `json:"disks" yaml:"disks"`
}

type ListCommandDiskItem struct {
	Id       string                `json:"id" yaml:"id"`
	Name     string                `json:"name" yaml:"name"`
	Type     string                `json:"type" yaml:"type"`
	Size     uint64                `json:"size" yaml:"size"`
	Children []ListCommandDiskItem `json:"children" yaml:"children"`
}

func (o ListCommandOutput) FormatPlain(writer io.Writer) error {
	l := list.NewWriter()
	l.SetStyle(commands.GlobalFlags.GetListStyle())
	l.SetOutputMirror(writer)

	for _, disk := range o.Disks {
		disk.FormatPlain(l)
	}

	l.Render()
	return nil
}

func (i ListCommandDiskItem) FormatPlain(writer list.Writer) {
	text := fmt.Sprintf("%s id=%s type=%s size=%s", i.Id, i.Name, i.Type, humanize.Bytes(i.Size))
	writer.AppendItem(text)

	if i.Children != nil {
		writer.Indent()
		for _, child := range i.Children {
			child.FormatPlain(writer)
		}
		writer.UnIndent()
	}
}

func (o ListCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (o ListCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   "list disks on a node",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := grpc.NewClient(commands.GlobalFlags.GetNodeAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := osmanager.NewMachineServiceClient(conn)

	disksResponse, err := client.GetDisks(ctx, &osmanager.GetDisksRequest{})
	if err != nil {
		return fmt.Errorf("listing disks: %w", err)
	}

	o := ListCommandOutput{}

	for _, disk := range disksResponse.Disks {
		o.Disks = append(o.Disks, mapDisk(disk))
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}

func mapDisk(disk *osmanager.Disk) ListCommandDiskItem {
	result := ListCommandDiskItem{
		Id:   disk.Id,
		Name: disk.Name,
		Type: disk.Type,
		Size: disk.SizeBytes,
	}

	for _, child := range disk.Children {
		result.Children = append(result.Children, mapDisk(child))
	}

	return result
}
