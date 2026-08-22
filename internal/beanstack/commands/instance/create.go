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

const (
	waitPollInterval = 30 * time.Second
	waitTimeout      = 5 * time.Minute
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
	kindFlag         string
	specFilePath     string
	startImmediately bool
	wait             bool
	flagSpec         specs.InstanceSpec
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new instance",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "kind",
				Usage:       "kind of the instance to create (vm, container)",
				Destination: &CreateCommandOptions.kindFlag,
				OnlyOnce:    true,
				Validator: func(s string) error {
					if s != "vm" && s != "container" {
						return fmt.Errorf("invalid instance kind: %q", s)
					}
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the instance to create (uuid format)",
				Destination: CreateCommandOptions.flagSpec.Id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the instance to create",
				Destination: CreateCommandOptions.flagSpec.Name,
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
				Destination: CreateCommandOptions.flagSpec.Resources.Cpu,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "memory",
				Usage:       "amount of ram to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: CreateCommandOptions.flagSpec.Resources.Memory,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "disk",
				Usage:       "amount of disk to allocate to the instance, specify like 1024M or 1G (overrides spec file)",
				Destination: CreateCommandOptions.flagSpec.Resources.Memory,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:     "readonly",
				Usage:    "make the root disk of the instance readonly",
				OnlyOnce: true,
				Action: func(_ context.Context, _ *cli.Command, b bool) error {
					CreateCommandOptions.flagSpec.RootFs.Readonly = &b
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "arch",
				Usage:       "architecture of the instance (overrides spec file)",
				Destination: CreateCommandOptions.flagSpec.Arch,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "node-pool",
				Usage:       "node pool to schedule the instance on (overrides spec file)",
				Destination: CreateCommandOptions.flagSpec.Scheduling.NodePool,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "scheduling-group",
				Usage:       "scheduling group to schedule the instance on (overrides spec file)",
				Destination: CreateCommandOptions.flagSpec.Scheduling.SchedulingGroup,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "image",
				Usage:       "image to use for the instance (overrides spec file)",
				Destination: CreateCommandOptions.flagSpec.Image,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "start",
				Usage:       "start the VM automatically after it is created",
				Destination: &CreateCommandOptions.startImmediately,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "wait",
				Usage:       "wait for the instance to be placed (or fail) before returning",
				Destination: &CreateCommandOptions.wait,
				OnlyOnce:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func createCmd(ctx context.Context, cmd *cli.Command) error {
	var spec specs.InstanceSpec
	if CreateCommandOptions.specFilePath != "" {
		var source io.Reader
		if CreateCommandOptions.specFilePath == "-" {
			source = os.Stdin
		} else {
			specFile, err := os.Open(CreateCommandOptions.specFilePath)
			if err != nil {
				return fmt.Errorf("opening spec file: %w", err)
			}
			//goland:noinspection GoUnhandledErrorResult
			defer specFile.Close()
			source = specFile
		}

		err := yaml.NewDecoder(source).Decode(&spec)
		if err != nil {
			return fmt.Errorf("decoding spec file: %w", err)
		}
	}

	if CreateCommandOptions.kindFlag == "" && spec.Kind == "" {
		return cliError.NewUsageError(cmd, "instance kind is required either via flag or spec file")
	}

	if CreateCommandOptions.kindFlag == "" {
		CreateCommandOptions.flagSpec.Kind = spec.Kind
	} else {
		CreateCommandOptions.flagSpec.Kind = specs.InstanceKind(CreateCommandOptions.kindFlag)
	}

	spec, err := spec.Merge(CreateCommandOptions.flagSpec)
	if err != nil {
		return fmt.Errorf("merging spec with flags: %w", err)
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewInstanceServiceClient(conn)

	var ramBytes uint64 = 0
	if spec.Resources.Memory != nil {
		ramBytes, err = humanize.ParseBytes(*spec.Resources.Memory)
		if err != nil {
			return fmt.Errorf("parsing memory bytes: %w", err)
		}
	}

	var diskBytes uint64 = 0
	if spec.Resources.Disk != nil {
		diskBytes, err = humanize.ParseBytes(*spec.Resources.Disk)
		if err != nil {
			return fmt.Errorf("parsing disk bytes: %w", err)
		}
	}

	macAddress := net.HardwareAddr{
		(byte(rand.Int31n(256)) & ^byte(0b1)) | byte(0b10),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
		byte(rand.Int31n(256)),
	}

	var networks []*northbound.NetworkInfo
	for _, n := range spec.Networks {
		networks = append(networks, &northbound.NetworkInfo{
			Id:         n.Id,
			MacAddress: macAddress.String(),
		})
	}

	createInstanceRequest := &northbound.CreateInstanceRequest{
		Id:    pointer.DerefOrZero(spec.Id),
		Name:  pointer.DerefOrZero(spec.Name),
		Arch:  pointer.DerefOrZero(spec.Arch),
		Image: *spec.Image, // TODO: allow nil image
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
		StartImmediately: CreateCommandOptions.startImmediately,
	}

	switch spec.Kind {
	case specs.InstanceKindVM:
		var cloudInit *types.CloudInitData
		if spec.VmDetails != nil && spec.VmDetails.CloudInit != nil {
			cloudInit = &types.CloudInitData{
				Vendor:  pointer.DerefOrZero(spec.VmDetails.CloudInit.Vendor),
				Meta:    pointer.DerefOrZero(spec.VmDetails.CloudInit.Metadata),
				User:    pointer.DerefOrZero(spec.VmDetails.CloudInit.User),
				Network: pointer.DerefOrZero(spec.VmDetails.CloudInit.Network),
			}
		}

		createInstanceRequest.Details = &northbound.CreateInstanceRequest_VmDetails{
			VmDetails: &northbound.VmDetails{
				CloudInit: cloudInit,
			},
		}

	case specs.InstanceKindMicroVM:
		createInstanceRequest.Details = &northbound.CreateInstanceRequest_MicroVmDetails{
			MicroVmDetails: &northbound.MicroVmDetails{
				Kernel: spec.MicroVmDetails.Kernel,
			},
		}

	case specs.InstanceKindContainer:
		var process *types.ContainerProcess
		if spec.ContainerDetails.Process != nil {
			var terminal *types.NullableBool
			if spec.ContainerDetails.Process.Terminal != nil {
				terminal = &types.NullableBool{Value: *spec.ContainerDetails.Process.Terminal}
			}

			var noNewPrivileges *types.NullableBool
			if spec.ContainerDetails.Process.NoNewPrivileges != nil {
				noNewPrivileges = &types.NullableBool{Value: *spec.ContainerDetails.Process.NoNewPrivileges}
			}

			process = &types.ContainerProcess{
				Args:            spec.ContainerDetails.Process.Args,
				Cwd:             spec.ContainerDetails.Process.Cwd,
				Env:             spec.ContainerDetails.Process.Env,
				Terminal:        terminal,
				NoNewPrivileges: noNewPrivileges,
			}
		}

		createInstanceRequest.Details = &northbound.CreateInstanceRequest_ContainerDetails{
			ContainerDetails: &northbound.ContainerDetails{
				Process:  process,
				User:     nil,
				Hostname: spec.ContainerDetails.Hostname,
			},
		}

	default:
		return fmt.Errorf("unknown instance kind: %q", spec.Kind)
	}

	createResponse, err := client.CreateInstance(ctx, createInstanceRequest)
	if err != nil {
		return fmt.Errorf("calling controlplane to create instance: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}

	if CreateCommandOptions.wait {
		reservationStatus, reservationError, err := waitForPlacement(ctx, conn, client, createResponse.GetId())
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

type placementResult struct {
	status   string
	errorMsg string
}

func waitForPlacement(ctx context.Context, conn *grpc.ClientConn, client northbound.InstanceServiceClient, identifier string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, waitTimeout)
	defer cancel()

	resultCh := make(chan placementResult, 2)

	go pollForPlacement(ctx, client, identifier, resultCh)
	go watchForPlacement(ctx, conn, identifier, resultCh)

	select {
	case result := <-resultCh:
		return result.status, result.errorMsg, nil
	case <-ctx.Done():
		return "", "", fmt.Errorf("timed out waiting for instance to be placed: %w", ctx.Err())
	}
}

func pollForPlacement(ctx context.Context, client northbound.InstanceServiceClient, identifier string, resultCh chan<- placementResult) {
	ticker := time.NewTicker(waitPollInterval)
	defer ticker.Stop()

	for {
		response, err := client.InspectInstance(ctx, &northbound.InspectInstanceRequest{
			Identifier: identifier,
		})
		if err == nil {
			switch response.GetReservationStatus() {
			case "placed":
				resultCh <- placementResult{status: "placed"}
				return
			case "failed":
				resultCh <- placementResult{status: "failed", errorMsg: response.GetReservationError()}
				return
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func watchForPlacement(ctx context.Context, conn *grpc.ClientConn, identifier string, resultCh chan<- placementResult) {
	eventsClient := northbound.NewEventServiceClient(conn)
	stream, err := eventsClient.Events(ctx)
	if err != nil {
		return
	}

	for {
		response, err := stream.Recv()
		if err != nil {
			return
		}

		instanceEvent := response.GetEvent().GetInstanceEvent()
		if instanceEvent.GetInstanceId() != identifier {
			continue
		}

		switch kind := instanceEvent.GetKind().(type) {
		case *types.InstanceEvent_PlacedEvent:
			resultCh <- placementResult{status: "placed"}
			return
		case *types.InstanceEvent_PlacementFailedEvent:
			resultCh <- placementResult{status: "failed", errorMsg: kind.PlacementFailedEvent.GetError()}
			return
		}
	}
}
