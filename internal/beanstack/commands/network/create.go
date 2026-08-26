package network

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
	Id        string
	Name      string
	Transport string
	Fdb       string
	VlanId    uint32
	Nat       bool
	Subnet    string
	Ipam      string
}

func CreateCommand() *cli.Command {
	return &cli.Command{
		Name:  "create",
		Usage: "create a new network",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "id",
				Usage:       "id of the network to create (uuid format)",
				Destination: &CreateCommandOptions.Id,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "name",
				Usage:       "name of the network to create",
				Destination: &CreateCommandOptions.Name,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "transport",
				Usage:       "how this network's segments reach each other across nodes: vxlan (default) or vlan",
				Value:       "vxlan",
				Destination: &CreateCommandOptions.Transport,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "fdb",
				Usage:       "vxlan only: who owns the forwarding-database entries, vtep (default, beanstack-managed) or evpn (fabric-managed via frr)",
				Value:       "vtep",
				Destination: &CreateCommandOptions.Fdb,
				OnlyOnce:    true,
			},
			&cli.Uint32Flag{
				Name:        "vlan-id",
				Usage:       "vlan only: the existing, operator-trunked vlan id this network maps to",
				Destination: &CreateCommandOptions.VlanId,
				OnlyOnce:    true,
			},
			&cli.BoolFlag{
				Name:        "nat",
				Usage:       "give this network outbound internet access via nat",
				Destination: &CreateCommandOptions.Nat,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "subnet",
				Usage:       "CIDR subnet for this network's gateway (required when --nat is set), e.g. 10.66.0.0/24",
				Destination: &CreateCommandOptions.Subnet,
				OnlyOnce:    true,
			},
			&cli.StringFlag{
				Name:        "ipam",
				Usage:       "who assigns addresses on this network: auto (beanstack picks one per adapter), manual (you supply one per adapter) or unmanaged (beanstack assigns none, you own addressing)",
				DefaultText: "auto when --subnet is set, otherwise manual",
				Destination: &CreateCommandOptions.Ipam,
				OnlyOnce:    true,
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

func buildTransport() (*northbound.CreateNetworkRequest_Vlan, *northbound.CreateNetworkRequest_Vxlan, error) {
	switch CreateCommandOptions.Transport {
	case "vlan":
		if CreateCommandOptions.VlanId == 0 {
			return nil, nil, fmt.Errorf("--vlan-id is required when --transport=vlan")
		}
		return &northbound.CreateNetworkRequest_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: CreateCommandOptions.VlanId},
		}, nil, nil

	case "vxlan":
		vxlan := &northbound.VxlanTransport{}
		switch CreateCommandOptions.Fdb {
		case "vtep":
			vxlan.Fdb = &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}}
		case "evpn":
			vxlan.Fdb = &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}}
		default:
			return nil, nil, fmt.Errorf("unknown --fdb %q, expected vtep or evpn", CreateCommandOptions.Fdb)
		}
		return nil, &northbound.CreateNetworkRequest_Vxlan{Vxlan: vxlan}, nil

	default:
		return nil, nil, fmt.Errorf("unknown --transport %q, expected vxlan or vlan", CreateCommandOptions.Transport)
	}
}

func buildIpamMode() (northbound.IpamMode, error) {
	switch CreateCommandOptions.Ipam {
	case "auto":
		return northbound.IpamMode_IpamAuto, nil
	case "manual":
		return northbound.IpamMode_IpamManual, nil
	case "unmanaged":
		return northbound.IpamMode_IpamUnmanaged, nil
	case "":
		if CreateCommandOptions.Subnet == "" {
			return northbound.IpamMode_IpamManual, nil
		}
		return northbound.IpamMode_IpamAuto, nil
	default:
		return 0, fmt.Errorf("unknown --ipam %q, expected auto, manual or unmanaged", CreateCommandOptions.Ipam)
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	vlan, vxlan, err := buildTransport()
	if err != nil {
		return err
	}

	ipamMode, err := buildIpamMode()
	if err != nil {
		return err
	}

	if CreateCommandOptions.Nat && CreateCommandOptions.Subnet == "" {
		return fmt.Errorf("--subnet is required when --nat is set")
	}

	req := &northbound.CreateNetworkRequest{
		Id:         CreateCommandOptions.Id,
		Name:       CreateCommandOptions.Name,
		NatEnabled: CreateCommandOptions.Nat,
		Subnet:     CreateCommandOptions.Subnet,
		IpamMode:   ipamMode,
	}
	if vlan != nil {
		req.Transport = vlan
	} else {
		req.Transport = vxlan
	}

	configManager := config.NewManager()
	_, profile := configManager.GetCurrentProfile()

	conn, err := grpc.NewClient(profile.Endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("creating grpc client: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	client := northbound.NewNetworkServiceClient(conn)

	createResponse, err := client.CreateNetwork(ctx, req)
	if err != nil {
		return fmt.Errorf("calling northbound create network endpoint: %w", err)
	}

	createOutput := CreateOutput{
		Id: createResponse.GetId(),
	}
	output.WriteOutput(createOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
