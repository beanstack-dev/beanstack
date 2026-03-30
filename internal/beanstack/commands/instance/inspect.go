package instance

import (
	"beanstack/api/controlplane/northbound"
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

	tw.AppendHeader(table.Row{"KIND", "ID", "NAME", "IMAGE", "DIGEST", "CPU", "MEMORY", "DISK", "NODE POOL", "GROUP", "ARCH"})
	tw.AppendRow(table.Row{
		o.Spec.Kind,
		*o.Spec.Id,
		*o.Spec.Name,
		o.Spec.Image.Url,
		*o.Spec.Image.Hash,
		*o.Spec.Resources.Cpu,
		*o.Spec.Resources.Memory,
		*o.Spec.Resources.Disk,
		*o.Spec.Scheduling.NodePool,
		*o.Spec.Scheduling.SchedulingGroup,
		*o.Spec.Scheduling.Arch,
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
	_, profile := configManager.GetCurrentProfile()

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
			Id:   &response.Id,
			Name: &response.Name,
			Image: specs.ImageInfo{
				Url:  response.ImageInfo.Url,
				Hash: &response.ImageInfo.Digest,
			},
			Scheduling: specs.SchedulingInfo{
				NodePool:        &response.SchedulingInfo.NodePool,
				SchedulingGroup: &response.SchedulingInfo.Group,
				Arch:            &response.SchedulingInfo.Arch,
			},
			Resources: specs.Resources{
				Cpu:    &response.MachineSpec.CpuCores,
				Memory: pointer.To(humanize.Bytes(response.MachineSpec.RamBytes)),
				Disk:   pointer.To(humanize.Bytes(response.MachineSpec.DiskBytes)),
			},
			RootFs: specs.RootFs{
				Readonly: &response.ReadonlyDisk,
			},
		},
	}

	for _, network := range response.Networks {
		o.Spec.Networks = append(o.Spec.Networks, specs.Network{
			Id: network.Id,
		})
	}

	switch d := response.Details.(type) {
	case *northbound.InspectInstanceResponse_VmDetails:
		o.Spec.Kind = specs.InstanceKindVM

	case *northbound.InspectInstanceResponse_MicroVmDetails:
		o.Spec.Kind = specs.InstanceKindMicroVM

	case *northbound.InspectInstanceResponse_ContainerDetails:
		o.Spec.Kind = specs.InstanceKindContainer

	default:
		return fmt.Errorf("unsupported instance details type: %T", d)
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}
