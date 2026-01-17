package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/config"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/dustin/go-humanize"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

var createCommandOptions CreateCommandOptions

type CreateCommandOptions struct {
	identifier   string
	specFilePath string
	flagSpec     CreateSpec
}

type CreateSpec struct {
	CpuCores        uint32        `yaml:"cpuCores" validate:"gt=0"`
	DiskBytes       string        `yaml:"diskBytes"`
	RamBytes        string        `yaml:"ramBytes"`
	Arch            string        `yaml:"arch"`
	NodePool        string        `yaml:"nodePool"`
	SchedulingGroup string        `yaml:"schedulingGroup"`
	ImageUrl        string        `yaml:"imageUrl"`
	ImageHash       string        `yaml:"imageHash"`
	Networks        []NetworkSpec `yaml:"networks"`
	CloudInit       CloudInit     `yaml:"cloudInit"`
}

type NetworkSpec struct {
	Id         string `yaml:"id"`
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

	if c.flagSpec.CpuCores != 0 {
		spec.CpuCores = c.flagSpec.CpuCores
	}

	if c.flagSpec.DiskBytes != "" {
		spec.DiskBytes = c.flagSpec.DiskBytes
	}

	if c.flagSpec.RamBytes != "" {
		spec.RamBytes = c.flagSpec.RamBytes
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
				Name:        "spec-file",
				Usage:       "path to the instance spec file",
				Destination: &createCommandOptions.specFilePath,
				TakesFile:   true,
				OnlyOnce:    true,
			},
			&cli.Uint32Flag{
				Name:        "cpu-cores",
				Usage:       "number of cpu cores to allocate to the instance (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.CpuCores,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "ram",
				Usage:       "amount of ram to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.RamBytes,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "disk",
				Usage:       "amount of disk to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: &createCommandOptions.flagSpec.DiskBytes,
				OnlyOnce:    true,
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
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &createCommandOptions.identifier,
				UsageText:   "id of the instance to create",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	_, err := uuid.Parse(createCommandOptions.identifier)
	if err != nil {
		return fmt.Errorf("invalid identifier, must be a uuid: %w", err)
	}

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

	ramBytes, err := humanize.ParseBytes(spec.RamBytes)
	if err != nil {
		return fmt.Errorf("parsing ram bytes: %w", err)
	}

	diskBytes, err := humanize.ParseBytes(spec.DiskBytes)
	if err != nil {
		return fmt.Errorf("parsing disk bytes: %w", err)
	}

	var networks []*northbound.NetworkInfo
	for _, n := range spec.Networks {
		networks = append(networks, &northbound.NetworkInfo{
			NetworkId:  n.Id,
			MacAddress: n.MacAddress,
		})
	}

	_, err = client.CreateInstance(ctx, &northbound.CreateInstanceRequest{
		InstanceId: createCommandOptions.identifier,
		ImageInfo: &types.ImageInfo{
			Url:    spec.ImageUrl,
			Digest: spec.ImageHash,
		},
		MachineSpec: &types.MachineSpec{
			CpuCores:  spec.CpuCores,
			RamBytes:  ramBytes,
			DiskBytes: diskBytes,
		},
		SchedulingInfo: &types.SchedulingInfo{
			Group:    spec.SchedulingGroup,
			NodePool: spec.NodePool,
		},
		Arch:     spec.Arch,
		Networks: networks,
		CloudInit: &types.CloudInitData{
			Vendor:  spec.CloudInit.Vendor,
			Meta:    spec.CloudInit.Metadata,
			User:    spec.CloudInit.User,
			Network: spec.CloudInit.Network,
		},
	})
	if err != nil {
		return fmt.Errorf("calling agent to create instance: %w", err)
	}

	return nil
}
