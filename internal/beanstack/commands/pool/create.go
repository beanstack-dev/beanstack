package pool

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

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
	Id       string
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
				Destination: &CreateCommandOptions.Id,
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
		Id:   CreateCommandOptions.Id,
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
		Id:   CreateCommandOptions.Id,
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

	client := northbound.NewPoolServiceClient(conn)

	createResponse, err := client.CreatePool(ctx, req)
	if err != nil {
		return fmt.Errorf("calling northbound create pool endpoint: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}
	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
