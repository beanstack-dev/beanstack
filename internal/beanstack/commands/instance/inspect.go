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

	"connectrpc.com/connect"
	"github.com/dustin/go-humanize"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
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
		pointer.DerefOrZero(o.Spec.ID),
		pointer.DerefOrZero(o.Spec.Name),
		pointer.DerefOrZero(o.Spec.Image),
		pointer.DerefOrZero(o.Spec.Resources.CPU),
		pointer.DerefOrZero(o.Spec.Resources.Memory),
		pointer.DerefOrZero(o.Spec.Resources.Disk),
		pointer.DerefOrZero(o.Spec.Scheduling.NodePool),
		pointer.DerefOrZero(o.Spec.Scheduling.SchedulingGroup),
		pointer.DerefOrZero(o.Spec.Arch),
	})

	tw.Render()

	return nil
}

func (o InspectCommandOutput) FormatJSON(writer io.Writer) error {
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

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewInstanceServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	response, err := client.InspectInstance(ctx, connect.NewRequest(&northbound.InspectInstanceRequest{
		Identifier: InspectCommandOptions.Identifier,
	}))
	if err != nil {
		return fmt.Errorf("calling northbound inspect instance endpoint: %w", err)
	}

	o := InspectCommandOutput{
		Spec: &specs.InstanceSpec{
			ID:    pointer.To(response.Msg.GetId()),
			Name:  pointer.To(response.Msg.GetName()),
			Arch:  pointer.To(response.Msg.GetArch()),
			Image: pointer.To(response.Msg.GetImage()),
			Scheduling: specs.SchedulingInfo{
				NodePool:        pointer.To(response.Msg.GetSchedulingInfo().GetNodePool()),
				SchedulingGroup: pointer.To(response.Msg.GetSchedulingInfo().GetGroup()),
			},
			Resources: specs.Resources{
				CPU:    pointer.To(response.Msg.GetMachineSpec().GetCpuCores()),
				Memory: pointer.To(humanize.Bytes(response.Msg.GetMachineSpec().GetRamBytes())),
				Disk:   pointer.To(humanize.Bytes(response.Msg.GetMachineSpec().GetDiskBytes())),
			},
			RootFs: specs.RootFs{
				Readonly: pointer.To(response.Msg.GetReadonlyDisk()),
			},
		},
	}

	for _, network := range response.Msg.GetNetworks() {
		o.Spec.Networks = append(o.Spec.Networks, specs.Network{
			ID:        network.GetId(),
			Name:      network.GetName(),
			Addresses: network.GetAddresses(),
			Aliases:   network.GetAliases(),
		})
	}

	switch d := response.Msg.Details.(type) {
	case *northbound.InspectInstanceResponse_VmDetails:
		o.Spec.Kind = specs.InstanceKindVM
		o.Spec.VMDetails = &specs.VMSpec{
			CloudInit: cloudInitSpecOf(d.VmDetails.GetCloudInit()),
		}

	case *northbound.InspectInstanceResponse_MicroVmDetails:
		o.Spec.Kind = specs.InstanceKindMicroVM
		o.Spec.MicroVMDetails = &specs.MicroVMSpec{
			Kernel:    d.MicroVmDetails.GetKernel(),
			CloudInit: cloudInitSpecOf(d.MicroVmDetails.GetCloudInit()),
		}

	case *northbound.InspectInstanceResponse_ContainerDetails:
		o.Spec.Kind = specs.InstanceKindContainer
		o.Spec.ContainerDetails = &specs.ContainerSpec{
			Process: processSpecOf(d.ContainerDetails.GetProcess()),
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
