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

	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type InspectCommandOutput struct {
	Spec *specs.InstanceSpec
}

func (o InspectCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"KIND", "ID", "NAME", "IMAGE", "CPU", "MEMORY", "DISK", "NODE POOL", "GROUP", "ARCH"})
	tw.AppendRow(table.Row{
		o.Spec.Kind,
		pointer.DerefOrZero(o.Spec.Id),
		pointer.DerefOrZero(o.Spec.Name),
		pointer.DerefOrZero(o.Spec.Image),
		pointer.DerefOrZero(o.Spec.Resources.Cpu),
		pointer.DerefOrZero(o.Spec.Resources.Memory),
		pointer.DerefOrZero(o.Spec.Resources.Disk),
		pointer.DerefOrZero(o.Spec.Scheduling.NodePool),
		pointer.DerefOrZero(o.Spec.Scheduling.SchedulingGroup),
		pointer.DerefOrZero(o.Spec.Arch),
	})

	tw.Render()
	return nil
}

func (o InspectCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(o.Spec)
	if err != nil {
		return fmt.Errorf("formatting json: %w", err)
	}
	return nil
}

func (o InspectCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(o.Spec)
	if err != nil {
		return fmt.Errorf("formatting yaml: %w", err)
	}
	return nil
}

var InspectCommandOptions struct {
	Identifier string
}

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:    "inspect",
		Usage:   "inspect a beanstack instance",
		Action:  inspectCmd,
		Suggest: true,
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:        "identifier",
				Destination: &InspectCommandOptions.Identifier,
				UsageText:   "identifier of the instance to inspect",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
		},
		ArgsUsage: "<identifier>",
	}
}

func inspectCmd(ctx context.Context, cmd *cli.Command) error {
	if InspectCommandOptions.Identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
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
	response, err := client.InspectInstance(ctx, &northbound.InspectInstanceRequest{
		Identifier: InspectCommandOptions.Identifier,
	})
	if err != nil {
		return fmt.Errorf("calling northbound inspect instance endpoint: %w", err)
	}

	o := InspectCommandOutput{
		Spec: &specs.InstanceSpec{
			Id:    pointer.To(response.GetId()),
			Name:  pointer.To(response.GetName()),
			Arch:  pointer.To(response.GetArch()),
			Image: pointer.To(response.GetImage()),
			Scheduling: specs.SchedulingInfo{
				NodePool:        pointer.To(response.GetSchedulingInfo().GetNodePool()),
				SchedulingGroup: pointer.To(response.GetSchedulingInfo().GetGroup()),
			},
			Resources: specs.Resources{
				Cpu:    pointer.To(response.GetMachineSpec().GetCpuCores()),
				Memory: pointer.To(humanize.Bytes(response.GetMachineSpec().GetRamBytes())),
				Disk:   pointer.To(humanize.Bytes(response.GetMachineSpec().GetDiskBytes())),
			},
			RootFs: specs.RootFs{
				Readonly: pointer.To(response.GetReadonlyDisk()),
			},
		},
	}

	for _, network := range response.GetNetworks() {
		o.Spec.Networks = append(o.Spec.Networks, specs.Network{
			Id:        network.GetId(),
			Name:      network.GetName(),
			Addresses: network.GetAddresses(),
		})
	}

	switch d := response.Details.(type) {
	case *northbound.InspectInstanceResponse_VmDetails:
		o.Spec.Kind = specs.InstanceKindVM
		o.Spec.VmDetails = &specs.VmSpec{
			CloudInit: cloudInitSpecOf(d.VmDetails.GetCloudInit()),
		}

	case *northbound.InspectInstanceResponse_MicroVmDetails:
		o.Spec.Kind = specs.InstanceKindMicroVM
		o.Spec.MicroVmDetails = &specs.MicroVmSpec{
			Kernel:    d.MicroVmDetails.GetKernel(),
			CloudInit: cloudInitSpecOf(d.MicroVmDetails.GetCloudInit()),
		}

	case *northbound.InspectInstanceResponse_ContainerDetails:
		o.Spec.Kind = specs.InstanceKindContainer
		o.Spec.ContainerDetails = &specs.ContainerSpec{
			Hostname: d.ContainerDetails.GetHostname(),
			Process:  processSpecOf(d.ContainerDetails.GetProcess()),
		}

	default:
		return fmt.Errorf("unsupported instance details type: %T", d)
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}

func cloudInitSpecOf(data *types.CloudInitData) *specs.CloudInit {
	if data == nil {
		return nil
	}

	return &specs.CloudInit{
		Metadata: nonEmpty(data.GetMeta()),
		Vendor:   nonEmpty(data.GetVendor()),
		User:     nonEmpty(data.GetUser()),
		Network:  nonEmpty(data.GetNetwork()),
	}
}

func processSpecOf(process *types.ContainerProcess) *specs.Process {
	if process == nil {
		return nil
	}

	spec := &specs.Process{
		Args: process.GetArgs(),
		Env:  process.GetEnv(),
		Cwd:  process.GetCwd(),
	}

	if process.GetTerminal() != nil {
		spec.Terminal = pointer.To(process.GetTerminal().GetValue())
	}

	if process.GetNoNewPrivileges() != nil {
		spec.NoNewPrivileges = pointer.To(process.GetNoNewPrivileges().GetValue())
	}

	return spec
}

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}

	return pointer.To(value)
}
