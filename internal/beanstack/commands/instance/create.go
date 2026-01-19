package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/beanstack/output"
	"beanstack/internal/utils/pointer"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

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
	tw.AppendHeader(table.Row{"ID"})
	tw.AppendRow(table.Row{c.Id})
	render := tw.Render()
	_, err := writer.Write([]byte(render))
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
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

var createCommandOptions CreateCommandOptions

type CreateCommandOptions struct {
	specFilePath string
	flagSpec     CreateSpec
}

type CreateSpec struct {
	Id              string        `yaml:"id"`
	Name            string        `yaml:"name"`
	Cpu             uint32        `yaml:"cpu"`
	Disk            string        `yaml:"disk"`
	Memory          string        `yaml:"memory"`
	Readonly        *bool         `yaml:"readonly"`
	Arch            string        `yaml:"arch"`
	NodePool        string        `yaml:"nodePool"`
	SchedulingGroup string        `yaml:"schedulingGroup"`
	ImageUrl        string        `yaml:"imageUrl"`
	ImageHash       string        `yaml:"imageHash"`
	Networks        []NetworkSpec `yaml:"networks"`
	CloudInit       CloudInit     `yaml:"cloudInit"`
}

type NetworkSpec struct {
	Identifier string `yaml:"identifier"`
	MacAddress string `yaml:"macAddress"`
}

type CloudInit struct {
	Metadata string `yaml:"metadata"`
	Vendor   string `yaml:"vendor"`
	User     string `yaml:"user"`
	Network  string `yaml:"network"`
}

func (c CreateCommandOptions) EffectiveSpec() (CreateSpec, error) {
	var spec CreateSpec
	if c.specFilePath != "" {
		var source io.Reader
		if c.specFilePath == "-" {
			source = os.Stdin
		} else {
			specFile, err := os.Open(c.specFilePath)
			if err != nil {
				return spec, fmt.Errorf("opening spec file: %w", err)
			}
			defer specFile.Close()
			source = specFile
		}

		err := yaml.NewDecoder(source).Decode(&spec)
		if err != nil {
			return spec, fmt.Errorf("decoding spec file: %w", err)
		}
	}

	if c.flagSpec.Cpu != 0 {
		spec.Cpu = c.flagSpec.Cpu
	}

	if c.flagSpec.Disk != "" {
		spec.Disk = c.flagSpec.Disk
	}

	if c.flagSpec.Memory != "" {
		spec.Memory = c.flagSpec.Memory
	}

	if c.flagSpec.Readonly != nil {
		spec.Readonly = c.flagSpec.Readonly
	}

	if c.flagSpec.Arch != "" {
		spec.Arch = c.flagSpec.Arch
	}

	if c.flagSpec.NodePool != "" {
		spec.NodePool = c.flagSpec.NodePool
	}

	if c.flagSpec.SchedulingGroup != "" {
		spec.SchedulingGroup = c.flagSpec.SchedulingGroup
	}

	if c.flagSpec.ImageUrl != "" {
		spec.ImageUrl = c.flagSpec.ImageUrl
	}

	if c.flagSpec.ImageHash != "" {
		spec.ImageHash = c.flagSpec.ImageHash
	}

	return spec, nil
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:    "create",
		Aliases: []string{"new"},
		Usage:   "create a new instance",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the instance to create (uuid format)",
				Destination: &createCommandOptions.flagSpec.Id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the instance to create",
				Destination: &createCommandOptions.flagSpec.Name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "spec-file",
				Usage:       "path to the instance spec file",
				Destination: &createCommandOptions.specFilePath,
				TakesFile:   true,
				OnlyOnce:    true,
			},
			&cli.Uint32Flag{
				Name:        "cpu",
				Usage:       "number of cpu cores to allocate to the instance (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.Cpu,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "memory",
				Usage:       "amount of ram to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.Memory,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "disk",
				Usage:       "amount of disk to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.Disk,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:     "readonly",
				Usage:    "make the root disk of the instance readonly",
				OnlyOnce: true,
				Action: func(_ context.Context, _ *cli.Command, b bool) error {
					createCommandOptions.flagSpec.Readonly = &b
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "arch",
				Usage:       "architecture of the instance (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.Arch,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "node pool to schedule the instance on (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.NodePool,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "scheduling-group",
				Usage:       "scheduling group to schedule the instance on (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.SchedulingGroup,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "image-url",
				Usage:       "url of the image to use for the instance (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.ImageUrl,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "image-hash",
				Usage:       "hash of the image to use for the instance (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.ImageHash,
				OnlyOnce:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {

	spec, err := createCommandOptions.EffectiveSpec()
	if err != nil {
		return fmt.Errorf("reading spec: %w", err)
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	defer conn.Close()

	client := northbound.NewInstanceServiceClient(conn)

	ramBytes, err := humanize.ParseBytes(spec.Memory)
	if err != nil {
		return fmt.Errorf("parsing memory bytes: %w", err)
	}

	diskBytes, err := humanize.ParseBytes(spec.Disk)
	if err != nil {
		return fmt.Errorf("parsing disk bytes: %w", err)
	}

	var networks []*northbound.NetworkInfo
	for _, n := range spec.Networks {
		networks = append(networks, &northbound.NetworkInfo{
			NetworkIdentifier: n.Identifier,
			MacAddress:        n.MacAddress,
		})
	}

	createResponse, err := client.CreateInstance(ctx, &northbound.CreateInstanceRequest{
		Id:   spec.Id,
		Name: spec.Name,
		ImageInfo: &types.ImageInfo{
			Url:    spec.ImageUrl,
			Digest: spec.ImageHash,
		},
		MachineSpec: &types.MachineSpec{
			CpuCores:  spec.Cpu,
			RamBytes:  ramBytes,
			DiskBytes: diskBytes,
		},
		ReadonlyDisk: pointer.DerefOrZero(spec.Readonly),
		SchedulingInfo: &types.SchedulingInfo{
			Group:    spec.SchedulingGroup,
			NodePool: spec.NodePool,
		},
		Arch:     spec.Arch,
		Networks: networks,
		Details: &northbound.CreateInstanceRequest_VmDetails{
			VmDetails: &northbound.VmDetails{
				CloudInit: &types.CloudInitData{
					Vendor:  spec.CloudInit.Vendor,
					Meta:    spec.CloudInit.Metadata,
					User:    spec.CloudInit.User,
					Network: spec.CloudInit.Network,
				},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("calling agent to create instance: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}
	output.WriteOutput(createOutput)

	return nil
}
