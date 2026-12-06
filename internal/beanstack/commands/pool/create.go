package pool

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
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type CreateOutput struct {
	ID string `json:"id" yaml:"id"`
}

func (c CreateOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID"})
	tw.AppendRow(table.Row{c.ID})

	tw.Render()

	return nil
}

func (c CreateOutput) FormatJSON(writer io.Writer) error {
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
	ID       string
	Name     string
	Driver   string
	CephPool string
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new storage pool",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the pool to create (uuid format)",
				Destination: &CreateCommandOptions.ID,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the pool to create",
				Destination: &CreateCommandOptions.Name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "driver",
				Usage:       "storage backend for this pool: ceph (cluster-wide, volumes attach on any node) or local (node-local, each volume lives on one node)",
				Destination: &CreateCommandOptions.Driver,
				OnlyOnce:    true,
				Required:    true,
				Validator: func(s string) error {
					_, err := getDriver(s)
					if err != nil {
						return err
					}

					return nil
				},
			},
			&cli.StringFlag{
				Name:        "ceph-pool",
				Usage:       "ceph only: an existing rbd pool to create this pool's volumes in, managed by you",
				DefaultText: "beanstack creates and owns an rbd pool named after this pool",
				Destination: &CreateCommandOptions.CephPool,
				OnlyOnce:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

type driver interface {
	request() (*northbound.CreatePoolRequest, error)
}

type cephDriver struct{}

func (cephDriver) request() (*northbound.CreatePoolRequest, error) {
	return &northbound.CreatePoolRequest{
		Id:   CreateCommandOptions.ID,
		Name: CreateCommandOptions.Name,
		Driver: &northbound.CreatePoolRequest_Ceph{
			Ceph: &northbound.CephDriver{Pool: CreateCommandOptions.CephPool},
		},
	}, nil
}

type localDriver struct{}

func (localDriver) request() (*northbound.CreatePoolRequest, error) {
	if CreateCommandOptions.CephPool != "" {
		return nil, fmt.Errorf("--ceph-pool is only valid with --driver=ceph")
	}

	return &northbound.CreatePoolRequest{
		Id:   CreateCommandOptions.ID,
		Name: CreateCommandOptions.Name,
		Driver: &northbound.CreatePoolRequest_Local{
			Local: &northbound.LocalDriver{},
		},
	}, nil
}

func getDriver(name string) (driver, error) {
	switch name {
	case "ceph":
		return cephDriver{}, nil
	case "local":
		return localDriver{}, nil
	default:
		return nil, fmt.Errorf("unknown driver %q, expected ceph or local", name)
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	driver, err := getDriver(CreateCommandOptions.Driver)
	if err != nil {
		return err
	}

	req, err := driver.request()
	if err != nil {
		return err
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewPoolServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	createResponse, err := client.CreatePool(ctx, connect.NewRequest(req))
	if err != nil {
		return fmt.Errorf("calling northbound create pool endpoint: %w", err)
	}

	createOutput := CreateOutput{
		ID: createResponse.Msg.GetId(),
	}
	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
