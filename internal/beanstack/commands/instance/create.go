package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/cliError"
	"beanstack/internal/utils/output"
	"beanstack/internal/utils/pointer"
	"beanstack/specs"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"os"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type CreateOutput struct {
	Id                string `json:"id" yaml:"id"`
	ReservationStatus string `json:"reservationStatus,omitempty" yaml:"reservationStatus,omitempty"`
}

func (c CreateOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	if c.ReservationStatus == "" {
		tw.AppendHeader(table.Row{"ID"})
		tw.AppendRow(table.Row{c.Id})
	} else {
		tw.AppendHeader(table.Row{"ID", "RESERVATION STATUS"})
		tw.AppendRow(table.Row{c.Id, c.ReservationStatus})
	}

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
	kind             string
	specFilePath     string
	id               string
	name             string
	arch             string
	image            string
	nodePool         string
	schedulingGroup  string
	cpu              uint32
	memory           string
	disk             string
	readonly         bool
	startImmediately bool
	wait             bool
	timeout          time.Duration
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new instance",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "kind",
				Usage:       "kind of the instance to create (vm, container, microvm)",
				Destination: &CreateCommandOptions.kind,
				OnlyOnce:    true,
				Validator: func(s string) error {
					err := validateInstanceKind(s)
					if err != nil {
						return err
					}
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the instance to create (uuid format)",
				Destination: &CreateCommandOptions.id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the instance to create",
				Destination: &CreateCommandOptions.name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "spec-file",
				Usage:       "path to the instance spec file",
				Destination: &CreateCommandOptions.specFilePath,
				TakesFile:   true,
				OnlyOnce:    true,
			},
			&cli.Uint32Flag{
				Name:        "cpu",
				Usage:       "number of cpu cores to allocate to the instance (overrides spec file)",
				Destination: &CreateCommandOptions.cpu,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "memory",
				Usage:       "amount of ram to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: &CreateCommandOptions.memory,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "disk",
				Usage:       "amount of disk to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: &CreateCommandOptions.disk,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "readonly",
				Usage:       "make the root disk of the instance readonly",
				Destination: &CreateCommandOptions.readonly,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "arch",
				Usage:       "architecture of the instance (overrides spec file)",
				Destination: &CreateCommandOptions.arch,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "node pool to schedule the instance on (overrides spec file)",
				Destination: &CreateCommandOptions.nodePool,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "scheduling-group",
				Usage:       "scheduling group to schedule the instance on (overrides spec file)",
				Destination: &CreateCommandOptions.schedulingGroup,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "image",
				Usage:       "image to use for the instance (overrides spec file)",
				Destination: &CreateCommandOptions.image,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "start",
				Usage:       "start the instance automatically after it is created",
				Destination: &CreateCommandOptions.startImmediately,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "wait",
				Usage:       "wait for the instance to be placed (or fail) before returning, note that placement is not readiness and a placed instance may not be started or reachable yet",
				Destination: &CreateCommandOptions.wait,
				OnlyOnce:    true,
			},
			&cli.DurationFlag{
				Name:        "timeout",
				Usage:       "how long to wait for the instance to be placed before giving up, e.g. 5m or 2m30s (only applies with --wait)",
				Value:       DefaultWaitTimeout,
				Destination: &CreateCommandOptions.timeout,
				OnlyOnce:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func createCmd(ctx context.Context, cmd *cli.Command) error {
	if cmd.IsSet("timeout") && !CreateCommandOptions.wait {
		return cliError.NewUsageError(cmd, "--timeout only applies with --wait")
	}

	spec, err := loadSpecFile(CreateCommandOptions.specFilePath)
	if err != nil {
		return fmt.Errorf("loading spec file: %w", err)
	}

	spec, err = spec.Merge(flagOverrides(cmd))
	if err != nil {
		return fmt.Errorf("merging spec with flags: %w", err)
	}

	err = spec.Validate()
	if err != nil {
		return err
	}

	createInstanceRequest, err := buildCreateInstanceRequest(spec, CreateCommandOptions.startImmediately)
	if err != nil {
		return fmt.Errorf("building create request: %w", err)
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

	client := northbound.NewInstanceServiceClient(conn)

	createResponse, err := client.CreateInstance(ctx, createInstanceRequest)
	if err != nil {
		return fmt.Errorf("calling controlplane to create instance: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}

	if CreateCommandOptions.wait {
		reservationStatus, reservationError, err := waitForPlacement(ctx, conn, client, createResponse.GetId(), CreateCommandOptions.timeout)
		if err != nil {
			return err
		}

		createOutput.ReservationStatus = reservationStatus
		if reservationStatus == "failed" {
			output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)
			return fmt.Errorf("instance failed to place: %s", reservationError)
		}
	}

	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)
	return nil
}

func loadSpecFile(path string) (specs.InstanceSpec, error) {
	var spec specs.InstanceSpec
	if path == "" {
		return spec, nil
	}

	var source io.Reader
	if path == "-" {
		source = os.Stdin
	} else {
		specFile, err := os.Open(path)
		if err != nil {
			return spec, fmt.Errorf("opening spec file: %w", err)
		}
		//goland:noinspection GoUnhandledErrorResult
		defer specFile.Close()
		source = specFile
	}

	decoder := yaml.NewDecoder(source)
	decoder.KnownFields(true)
	err := decoder.Decode(&spec)
	if err != nil {
		return spec, fmt.Errorf("decoding spec file: %w", err)
	}

	return spec, nil
}

func flagOverrides(cmd *cli.Command) specs.InstanceSpec {
	var overrides specs.InstanceSpec

	if cmd.IsSet("kind") {
		overrides.Kind = specs.InstanceKind(CreateCommandOptions.kind)
	}
	if cmd.IsSet("id") {
		overrides.Id = pointer.To(CreateCommandOptions.id)
	}
	if cmd.IsSet("name") {
		overrides.Name = pointer.To(CreateCommandOptions.name)
	}
	if cmd.IsSet("arch") {
		overrides.Arch = pointer.To(CreateCommandOptions.arch)
	}
	if cmd.IsSet("image") {
		overrides.Image = pointer.To(CreateCommandOptions.image)
	}
	if cmd.IsSet("cpu") {
		overrides.Resources.Cpu = pointer.To(CreateCommandOptions.cpu)
	}
	if cmd.IsSet("memory") {
		overrides.Resources.Memory = pointer.To(CreateCommandOptions.memory)
	}
	if cmd.IsSet("disk") {
		overrides.Resources.Disk = pointer.To(CreateCommandOptions.disk)
	}
	if cmd.IsSet("readonly") {
		overrides.RootFs.Readonly = pointer.To(CreateCommandOptions.readonly)
	}
	if cmd.IsSet("node-pool") {
		overrides.Scheduling.NodePool = pointer.To(CreateCommandOptions.nodePool)
	}
	if cmd.IsSet("scheduling-group") {
		overrides.Scheduling.SchedulingGroup = pointer.To(CreateCommandOptions.schedulingGroup)
	}

	return overrides
}

func buildCreateInstanceRequest(spec specs.InstanceSpec, startImmediately bool) (*northbound.CreateInstanceRequest, error) {
	ramBytes, err := humanize.ParseBytes(*spec.Resources.Memory)
	if err != nil {
		return nil, fmt.Errorf("parsing memory bytes: %w", err)
	}

	diskBytes, err := humanize.ParseBytes(*spec.Resources.Disk)
	if err != nil {
		return nil, fmt.Errorf("parsing disk bytes: %w", err)
	}

	networks := make([]*northbound.NetworkInfo, 0, len(spec.Networks))
	for _, n := range spec.Networks {
		networks = append(networks, &northbound.NetworkInfo{
			Id:         n.Id,
			Name:       n.Name,
			MacAddress: randomMacAddress().String(),
			Addresses:  n.Addresses,
			Aliases:    n.Aliases,
		})
	}

	req := &northbound.CreateInstanceRequest{
		Id:    pointer.DerefOrZero(spec.Id),
		Name:  pointer.DerefOrZero(spec.Name),
		Arch:  pointer.DerefOrZero(spec.Arch),
		Image: *spec.Image,
		MachineSpec: &types.MachineSpec{
			CpuCores:  pointer.DerefOrZero(spec.Resources.Cpu),
			RamBytes:  ramBytes,
			DiskBytes: diskBytes,
		},
		ReadonlyDisk: pointer.DerefOrZero(spec.RootFs.Readonly),
		SchedulingInfo: &types.SchedulingInfo{
			Group:    pointer.DerefOrZero(spec.Scheduling.SchedulingGroup),
			NodePool: pointer.DerefOrZero(spec.Scheduling.NodePool),
		},
		Networks:         networks,
		StartImmediately: startImmediately,
	}

	switch spec.Kind {
	case specs.InstanceKindVM:
		req.Details = buildVmDetails(spec.VmDetails)

	case specs.InstanceKindMicroVM:
		req.Details = buildMicroVmDetails(spec.MicroVmDetails)

	case specs.InstanceKindContainer:
		req.Details = buildContainerDetails(spec.ContainerDetails)

	default:
		return nil, fmt.Errorf("unknown instance kind: %q", spec.Kind)
	}

	return req, nil
}

func randomMacAddress() net.HardwareAddr {
	return net.HardwareAddr{
		(byte(rand.Int31n(256)) & ^byte(0b1)) | byte(0b10),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
	}
}

func buildVmDetails(spec *specs.VmSpec) *northbound.CreateInstanceRequest_VmDetails {
	var cloudInit *types.CloudInitData
	if spec != nil && spec.CloudInit != nil {
		cloudInit = &types.CloudInitData{
			Vendor:  pointer.DerefOrZero(spec.CloudInit.Vendor),
			Meta:    pointer.DerefOrZero(spec.CloudInit.Metadata),
			User:    pointer.DerefOrZero(spec.CloudInit.User),
			Network: pointer.DerefOrZero(spec.CloudInit.Network),
		}
	}

	return &northbound.CreateInstanceRequest_VmDetails{
		VmDetails: &northbound.VmDetails{
			CloudInit: cloudInit,
		},
	}
}

func buildMicroVmDetails(spec *specs.MicroVmSpec) *northbound.CreateInstanceRequest_MicroVmDetails {
	var cloudInit *types.CloudInitData
	if spec.CloudInit != nil {
		cloudInit = &types.CloudInitData{
			Vendor:  pointer.DerefOrZero(spec.CloudInit.Vendor),
			Meta:    pointer.DerefOrZero(spec.CloudInit.Metadata),
			User:    pointer.DerefOrZero(spec.CloudInit.User),
			Network: pointer.DerefOrZero(spec.CloudInit.Network),
		}
	}

	return &northbound.CreateInstanceRequest_MicroVmDetails{
		MicroVmDetails: &northbound.MicroVmDetails{
			Kernel:    spec.Kernel,
			CloudInit: cloudInit,
		},
	}
}

func buildContainerDetails(spec *specs.ContainerSpec) *northbound.CreateInstanceRequest_ContainerDetails {
	var process *types.ContainerProcess
	if spec.Process != nil {
		var terminal *types.NullableBool
		if spec.Process.Terminal != nil {
			terminal = &types.NullableBool{Value: *spec.Process.Terminal}
		}

		var noNewPrivileges *types.NullableBool
		if spec.Process.NoNewPrivileges != nil {
			noNewPrivileges = &types.NullableBool{Value: *spec.Process.NoNewPrivileges}
		}

		process = &types.ContainerProcess{
			Args:            spec.Process.Args,
			Cwd:             spec.Process.Cwd,
			Env:             spec.Process.Env,
			Terminal:        terminal,
			NoNewPrivileges: noNewPrivileges,
		}
	}

	return &northbound.CreateInstanceRequest_ContainerDetails{
		ContainerDetails: &northbound.ContainerDetails{
			Process: process,
		},
	}
}
