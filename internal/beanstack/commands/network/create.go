package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"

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
	Id             string
	Name           string
	Transport      string
	Fdb            string
	VlanId         uint32
	Nat            bool
	Subnet         string
	Ipam           string
	DnsMode        string
	DnsNameservers []string
	Node           string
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
				Usage:       "how this network's segments reach each other across nodes: vxlan (default), vlan, or local (a single-node network with no fabric)",
				Value:       "vxlan",
				Destination: &CreateCommandOptions.Transport,
				OnlyOnce:    true,
				Validator: func(s string) error {
					_, err := getTransport(s)
					if err != nil {
						return err
					}
					return nil
				},
			},
			&cli.StringFlag{
				Name:        "node",
				Usage:       "local transport only: the node this network lives on (default: the only node, when the cluster has exactly one)",
				Destination: &CreateCommandOptions.Node,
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
			&cli.StringFlag{
				Name:        "dns-mode",
				Usage:       "which dns servers instances on this network are told about: default (the platform default, currently none), none (never advertise any) or custom (advertise exactly --dns-nameservers)",
				DefaultText: "custom when --dns-nameservers is set, otherwise default",
				Destination: &CreateCommandOptions.DnsMode,
				OnlyOnce:    true,
			},
			&cli.StringSliceFlag{
				Name:        "dns-nameservers",
				Usage:       "comma-separated IPv4 dns server addresses to advertise, requires --dns-mode=custom",
				Destination: &CreateCommandOptions.DnsNameservers,
				Validator: func(values []string) error {
					for _, value := range values {
						address, err := netip.ParseAddr(value)
						if err != nil || !address.Is4() {
							return fmt.Errorf("%q must be a valid IPv4 address", value)
						}
					}
					return nil
				},
			},
		},
		Action:  createCmd,
		Suggest: true,
	}
}

type transport interface {
	request() (*northbound.CreateNetworkRequest, error)
}

type vlanTransport struct{}

func (vlanTransport) request() (*northbound.CreateNetworkRequest, error) {
	if CreateCommandOptions.VlanId == 0 {
		return nil, fmt.Errorf("--vlan-id is required when --transport=vlan")
	}
	return &northbound.CreateNetworkRequest{
		Transport: &northbound.CreateNetworkRequest_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: CreateCommandOptions.VlanId},
		},
	}, nil
}

type localTransport struct{}

func (localTransport) request() (*northbound.CreateNetworkRequest, error) {
	if CreateCommandOptions.VlanId != 0 {
		return nil, fmt.Errorf("--vlan-id only applies to --transport vlan")
	}
	return &northbound.CreateNetworkRequest{
		Transport: &northbound.CreateNetworkRequest_Local{
			Local: &northbound.LocalTransport{},
		},
	}, nil
}

type vxlanTransport struct{}

func (vxlanTransport) request() (*northbound.CreateNetworkRequest, error) {
	vxlan := &northbound.VxlanTransport{}
	switch CreateCommandOptions.Fdb {
	case "vtep":
		vxlan.Fdb = &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}}
	case "evpn":
		vxlan.Fdb = &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}}
	default:
		return nil, fmt.Errorf("unknown --fdb %q, expected vtep or evpn", CreateCommandOptions.Fdb)
	}
	return &northbound.CreateNetworkRequest{
		Transport: &northbound.CreateNetworkRequest_Vxlan{Vxlan: vxlan},
	}, nil
}

func getTransport(name string) (transport, error) {
	switch name {
	case "vlan":
		return vlanTransport{}, nil
	case "vxlan":
		return vxlanTransport{}, nil
	case "local":
		return localTransport{}, nil
	default:
		return nil, fmt.Errorf("unknown transport %q, expected vxlan, vlan or local", name)
	}
}

func buildDnsMode() (types.DnsMode, error) {
	switch CreateCommandOptions.DnsMode {
	case "default":
		return types.DnsMode_DnsDefault, nil
	case "none":
		return types.DnsMode_DnsNone, nil
	case "custom":
		return types.DnsMode_DnsCustom, nil
	case "":
		if len(CreateCommandOptions.DnsNameservers) > 0 {
			return types.DnsMode_DnsCustom, nil
		}
		return types.DnsMode_DnsDefault, nil
	default:
		return 0, fmt.Errorf("unknown --dns-mode %q, expected default, none or custom", CreateCommandOptions.DnsMode)
	}
}

func buildIpamMode() (types.IpamMode, error) {
	switch CreateCommandOptions.Ipam {
	case "auto":
		return types.IpamMode_IpamAuto, nil
	case "manual":
		return types.IpamMode_IpamManual, nil
	case "unmanaged":
		return types.IpamMode_IpamUnmanaged, nil
	case "":
		if CreateCommandOptions.Subnet == "" {
			return types.IpamMode_IpamManual, nil
		}
		return types.IpamMode_IpamAuto, nil
	default:
		return 0, fmt.Errorf("unknown --ipam %q, expected auto, manual or unmanaged", CreateCommandOptions.Ipam)
	}
}

func createCmd(ctx context.Context, _ *cli.Command) error {
	transport, err := getTransport(CreateCommandOptions.Transport)
	if err != nil {
		return err
	}

	req, err := transport.request()
	if err != nil {
		return err
	}

	ipamMode, err := buildIpamMode()
	if err != nil {
		return err
	}

	dnsMode, err := buildDnsMode()
	if err != nil {
		return err
	}

	if CreateCommandOptions.Nat && CreateCommandOptions.Subnet == "" {
		return fmt.Errorf("--subnet is required when --nat is set")
	}

	req.Id = CreateCommandOptions.Id
	req.Name = CreateCommandOptions.Name
	req.NatEnabled = CreateCommandOptions.Nat
	req.Subnet = CreateCommandOptions.Subnet
	req.IpamMode = ipamMode
	req.DnsMode = dnsMode
	req.DnsNameservers = CreateCommandOptions.DnsNameservers
	req.Node = CreateCommandOptions.Node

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
