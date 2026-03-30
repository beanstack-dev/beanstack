package devices

import (
	"beanstack/api/osmanager"
	"beanstack/internal/beanstack-os/commands"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jaypipes/pcidb"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	PcieDevices []ListCommandPcieDevice `json:"pcieDevices,omitempty" yaml:"pcieDevices,omitempty"`
}

type ListCommandPcieDevice struct {
	Address string `json:"address,omitempty" yaml:"address,omitempty"`

	DeviceId   string `json:"deviceId,omitempty" yaml:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty" yaml:"deviceName,omitempty"`

	VendorId   string `json:"vendorId,omitempty" yaml:"vendorId,omitempty"`
	VendorName string `json:"vendorName,omitempty" yaml:"vendorName,omitempty"`

	ClassId   string `json:"classId,omitempty" yaml:"classId,omitempty"`
	ClassName string `json:"className,omitempty" yaml:"className,omitempty"`
}

type ListCommandResolvedPcieDevice struct{}

func (o ListCommandOutput) FormatPlain(writer io.Writer) error {
	err := o.preFormat()
	if err != nil {
		return fmt.Errorf("preparing output: %w", err)
	}

	if len(o.PcieDevices) > 0 {
		pcieTw := table.NewWriter()
		pcieTw.SetStyle(commands.GlobalFlags.GetTableStyle())
		pcieTw.SetOutputMirror(writer)

		headers := table.Row{"ADDRESS", "DEVICE_ID", "VENDOR_ID", "CLASS_ID"}
		if ListCommandOptions.ResolvePcieDevices {
			headers = table.Row{"ADDRESS", "DEVICE_ID", "DEVICE_NAME", "VENDOR_ID", "VENDOR_NAME", "CLASS_ID", "CLASS_NAME"}
		}
		pcieTw.AppendHeader(headers)

		for _, device := range o.PcieDevices {
			if ListCommandOptions.ResolvePcieDevices {
				pcieTw.AppendRow(table.Row{device.Address, device.DeviceId, device.DeviceName, device.VendorId, device.VendorName, device.ClassId, device.ClassName})
			} else {
				pcieTw.AppendRow(table.Row{device.Address, device.DeviceId, device.VendorId, device.ClassId})
			}
		}

		pcieTw.Render()
	}

	return nil
}

func (o ListCommandOutput) FormatJson(writer io.Writer) error {
	err := o.preFormat()
	if err != nil {
		return fmt.Errorf("preparing output: %w", err)
	}

	err = json.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (o ListCommandOutput) FormatYaml(writer io.Writer) error {
	err := o.preFormat()
	if err != nil {
		return fmt.Errorf("preparing output: %w", err)
	}

	err = yaml.NewEncoder(writer).Encode(o)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}
	return nil
}

func (o ListCommandOutput) preFormat() error {
	if ListCommandOptions.ResolvePcieDevices && len(o.PcieDevices) > 0 {
		pci, err := pcidb.New()
		if err != nil {
			return fmt.Errorf("loading pci database: %w", err)
		}

		for i := range o.PcieDevices {
			device := &o.PcieDevices[i]

			vendor, ok := pci.Vendors[device.VendorId]
			if !ok {
				vendor = &pcidb.Vendor{Name: fmt.Sprintf("Unknown Vendor (0x%s)", device.VendorId)}
			}
			device.VendorName = vendor.Name

			class, ok := pci.Classes[device.ClassId[0:2]]
			if !ok {
				class = &pcidb.Class{Name: fmt.Sprintf("Unknown Class (0x%s)", device.ClassId)}
			} else {
				device.ClassName = class.Name

				var foundSubClass *pcidb.Subclass
				for _, subClass := range class.Subclasses {
					if subClass.ID == device.ClassId[2:4] {
						foundSubClass = subClass
						break
					}
				}

				if foundSubClass != nil {
					device.ClassName = fmt.Sprintf("%s.%s", class.Name, foundSubClass.Name)

					var foundProgIf *pcidb.ProgrammingInterface
					for _, progIf := range foundSubClass.ProgrammingInterfaces {
						if progIf.ID == device.ClassId[4:6] {
							foundProgIf = progIf
							break
						}
					}

					if foundProgIf != nil {
						device.ClassName = fmt.Sprintf("%s.%s", device.ClassName, foundProgIf.Name)
					}
				}
			}

			product, ok := pci.Products[fmt.Sprintf("%s%s", device.VendorId, device.DeviceId)]
			if !ok {
				product = &pcidb.Product{Name: fmt.Sprintf("Unknown Device (0x%s)", device.DeviceId)}
			}
			device.DeviceName = product.Name
		}
	}

	return nil
}

var ListCommandOptions struct {
	ResolvePcieDevices bool
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:        "resolve-pcie",
				Usage:       "resolve pcie device ids to names",
				Destination: &ListCommandOptions.ResolvePcieDevices,
				OnlyOnce:    true,
			},
		},
		Usage:  "list devices on a node",
		Action: listCmd,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := grpc.NewClient(commands.GlobalFlags.GetNodeAddress(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := osmanager.NewMachineServiceClient(conn)

	response, err := client.GetDevices(ctx, &osmanager.GetDevicesRequest{})
	if err != nil {
		return fmt.Errorf("listing devices: %w", err)
	}

	o := ListCommandOutput{}

	for _, device := range response.Devices {
		switch d := device.Device.(type) {
		case *osmanager.Device_Pcie:
			o.PcieDevices = append(o.PcieDevices, ListCommandPcieDevice{
				Address:  d.Pcie.Address,
				DeviceId: strip0xPrefix(d.Pcie.DeviceId),
				VendorId: strip0xPrefix(d.Pcie.VendorId),
				ClassId:  strip0xPrefix(d.Pcie.ClassId),
			})
		default:
			return fmt.Errorf("unknown device type: %T", device)
		}
	}

	output.WriteOutput(o, commands.GlobalFlags.OutputFormat)
	return nil
}

func strip0xPrefix(s string) string {
	if len(s) > 2 && s[:2] == "0x" {
		return s[2:]
	}
	return s
}
