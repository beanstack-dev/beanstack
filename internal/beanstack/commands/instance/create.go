package instance

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
	"beanstack/internal/utils/output"
	"beanstack/internal/utils/pointer"
	"beanstack/specs"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"time"

	"connectrpc.com/connect"
	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type CreateOutput struct {
	ID                string `json:"id" yaml:"id"`
	ReservationStatus string `json:"reservationStatus,omitempty" yaml:"reservationStatus,omitempty"`
}

func (c CreateOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	if c.ReservationStatus == "" {
		tw.AppendHeader(table.Row{"ID"})
		tw.AppendRow(table.Row{c.ID})
	} else {
		tw.AppendHeader(table.Row{"ID", "RESERVATION STATUS"})
		tw.AppendRow(table.Row{c.ID, c.ReservationStatus})
	}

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

	spec, err := loadSpecFile(ctx, CreateCommandOptions.specFilePath)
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

	createInstanceRequest, err := BuildCreateInstanceRequest(spec, CreateCommandOptions.startImmediately)
	if err != nil {
		return fmt.Errorf("building create request: %w", err)
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	createResponse, err := client.CreateInstance(ctx, connect.NewRequest(createInstanceRequest))
	if err != nil {
		return fmt.Errorf("calling controlplane to create instance: %w", err)
	}

	createOutput := CreateOutput{
		ID: createResponse.Msg.GetId(),
	}

	if CreateCommandOptions.wait {
		reservationStatus, reservationError, err := WaitForPlacement(ctx, conn, client, createResponse.Msg.GetId(), CreateCommandOptions.timeout)
		if err != nil {
			return err
		}

		createOutput.ReservationStatus, err = FormatReservationStatus(reservationStatus)
		if err != nil {
			return err
		}

		if reservationStatus == northbound.ReservationStatus_RESERVATION_STATUS_FAILED {
			output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)
			return fmt.Errorf("instance failed to place: %s", reservationError)
		}
	}

	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)

	return nil
}

func loadSpecFile(ctx context.Context, path string) (specs.InstanceSpec, error) {
	var spec specs.InstanceSpec
	if path == "" {
		return spec, nil
	}

	var source io.Reader
	if path == "-" {
		source = os.Stdin
	} else {
		specFile, err := os.Open(path) //nolint:gosec // The path is the spec file the user names.
		if err != nil {
			return spec, fmt.Errorf("opening spec file: %w", err)
		}
		defer logging.CloseAndLog(ctx, specFile, "instance spec file")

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
		overrides.ID = pointer.To(CreateCommandOptions.id)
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
		overrides.Resources.CPU = pointer.To(CreateCommandOptions.cpu)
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

func BuildCreateInstanceRequest(spec specs.InstanceSpec, startImmediately bool) (*northbound.CreateInstanceRequest, error) {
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
			Id:         n.ID,
			Name:       n.Name,
			MacAddress: randomMacAddress().String(),
			Addresses:  n.Addresses,
			Aliases:    n.Aliases,
		})
	}

	req := &northbound.CreateInstanceRequest{
		Id:    pointer.DerefOrZero(spec.ID),
		Name:  pointer.DerefOrZero(spec.Name),
		Arch:  pointer.DerefOrZero(spec.Arch),
		Image: *spec.Image,
		MachineSpec: &types.MachineSpec{
			CpuCores:  pointer.DerefOrZero(spec.Resources.CPU),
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
		req.Details = buildVMDetails(spec.VMDetails)

	case specs.InstanceKindMicroVM:
		req.Details = buildMicroVMDetails(spec.MicroVMDetails)

	case specs.InstanceKindContainer:
		req.Details = buildContainerDetails(spec.ContainerDetails)

	default:
		return nil, fmt.Errorf("unknown instance kind: %q", spec.Kind)
	}

	return req, nil
}

func randomMacAddress() net.HardwareAddr {
	mac := make(net.HardwareAddr, 6)
	for i := range mac {
		mac[i] = byte(rand.IntN(256)) //nolint:gosec // A MAC must be unique on its segment, not unpredictable.
	}

	mac[0] = mac[0]&^0b1 | 0b10

	return mac
}

func buildVMDetails(spec *specs.VMSpec) *northbound.CreateInstanceRequest_VmDetails {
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

func buildMicroVMDetails(spec *specs.MicroVMSpec) *northbound.CreateInstanceRequest_MicroVmDetails {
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
