package disk

import (
	"beanstack/api/osmanager"
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/list"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Disks []ListCommandDiskItem `json:"disks" yaml:"disks"`
}

type ListCommandDiskItem struct {
	ID       string                `json:"id" yaml:"id"`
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
	text := fmt.Sprintf("%s id=%s type=%s size=%s", i.ID, i.Name, i.Type, humanize.Bytes(i.Size))
	writer.AppendItem(text)

	if i.Children != nil {
		writer.Indent()

		for _, child := range i.Children {
			child.FormatPlain(writer)
		}

		writer.UnIndent()
	}
}

func (o ListCommandOutput) FormatJSON(writer io.Writer) error {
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
	conn, err := commands.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "os manager connection")

	client := osmanagerconnect.NewMachineServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	disksResponse, err := client.GetDisks(ctx, connect.NewRequest(&osmanager.GetDisksRequest{}))
	if err != nil {
		return fmt.Errorf("listing disks: %w", err)
	}

	o := ListCommandOutput{}

	for _, disk := range disksResponse.Msg.Disks {
		o.Disks = append(o.Disks, mapDisk(disk))
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)

	return nil
}

func mapDisk(disk *osmanager.Disk) ListCommandDiskItem {
	result := ListCommandDiskItem{
		ID:   disk.Id,
		Name: disk.Name,
		Type: disk.Type,
		Size: disk.SizeBytes,
	}

	for _, child := range disk.Children {
		result.Children = append(result.Children, mapDisk(child))
	}

	return result
}
