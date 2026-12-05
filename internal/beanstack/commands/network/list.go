package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

type ListCommandOutput struct {
	Networks []ListCommandOutputItem `json:"networks" yaml:"networks"`
}

func (l ListCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"ID", "Name", "Transport", "NAT", "Subnet", "IPAM", "DNS", "Status"})

	for _, network := range l.Networks {
		dns := network.DnsMode
		if len(network.DnsNameservers) > 0 {
			dns = fmt.Sprintf("%s(%s)", network.DnsMode, strings.Join(network.DnsNameservers, ","))
		}

		tw.AppendRow(table.Row{network.Id, network.Name, network.Transport, network.NatEnabled, network.Subnet, network.IpamMode, dns, network.Status})
	}

	tw.Render()

	return nil
}

func (l ListCommandOutput) FormatJson(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (l ListCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(l)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

type ListCommandOutputItem struct {
	Id             string   `json:"id" yaml:"id"`
	Name           string   `json:"name" yaml:"name"`
	Transport      string   `json:"transport" yaml:"transport"`
	NatEnabled     bool     `json:"nat_enabled" yaml:"nat_enabled"`
	Subnet         string   `json:"subnet" yaml:"subnet"`
	IpamMode       string   `json:"ipam_mode" yaml:"ipam_mode"`
	DnsMode        string   `json:"dns_mode" yaml:"dns_mode"`
	DnsNameservers []string `json:"dns_nameservers" yaml:"dns_nameservers"`
	NodeId         string   `json:"node_id,omitempty" yaml:"node_id,omitempty"`
	Status         string   `json:"status" yaml:"status"`
	StatusError    *string  `json:"status_error,omitempty" yaml:"status_error,omitempty"`
}

func formatIpamMode(mode types.IpamMode) (string, error) {
	switch mode {
	case types.IpamMode_IpamAuto:
		return "auto", nil
	case types.IpamMode_IpamManual:
		return "manual", nil
	case types.IpamMode_IpamUnmanaged:
		return "unmanaged", nil
	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func formatDnsMode(mode types.DnsMode) (string, error) {
	switch mode {
	case types.DnsMode_DnsDefault:
		return "default", nil
	case types.DnsMode_DnsNone:
		return "none", nil
	case types.DnsMode_DnsCustom:
		return "custom", nil
	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func formatNetworkStatus(status types.NetworkStatus) (string, error) {
	switch status {
	case types.NetworkStatus_NetworkStatusReady:
		return "ready", nil
	case types.NetworkStatus_NetworkStatusPending:
		return "pending", nil
	default:
		return "", fmt.Errorf("unknown network status: %s", status)
	}
}

func formatTransport(resp *northbound.ListNetworksResponse) (string, error) {
	switch transport := resp.GetTransport().(type) {
	case *northbound.ListNetworksResponse_Vlan:
		return fmt.Sprintf("vlan(%d)", transport.Vlan.GetVlanId()), nil

	case *northbound.ListNetworksResponse_Local:
		return "local", nil

	case *northbound.ListNetworksResponse_Vxlan:
		switch transport.Vxlan.GetFdb().(type) {
		case *northbound.VxlanTransport_Vtep:
			return "vxlan(vtep)", nil
		case *northbound.VxlanTransport_Evpn:
			return "vxlan(evpn)", nil
		default:
			return "", fmt.Errorf("unknown vxlan fdb: %T", transport.Vxlan.GetFdb())
		}

	default:
		return "", fmt.Errorf("unknown transport: %T", resp.GetTransport())
	}
}

func ListCommand() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Usage:   "list beanstack networks",
		Action:  listCmd,
		Suggest: true,
	}
}

func listCmd(ctx context.Context, _ *cli.Command) error {
	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northbound.NewNetworkServiceClient(conn)

	stream, err := client.ListNetworks(ctx, &northbound.ListNetworksRequest{})
	if err != nil {
		return fmt.Errorf("calling northbound list networks endpoint: %w", err)
	}

	listOutput := ListCommandOutput{
		Networks: make([]ListCommandOutputItem, 0),
	}

	for {
		resp, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("receiving northbound list networks response: %w", err)
		}

		ipamMode, err := formatIpamMode(resp.GetIpamMode())
		if err != nil {
			return err
		}

		dnsMode, err := formatDnsMode(resp.GetDnsMode())
		if err != nil {
			return err
		}

		transport, err := formatTransport(resp)
		if err != nil {
			return err
		}

		status, err := formatNetworkStatus(resp.GetStatus())
		if err != nil {
			return err
		}

		listOutput.Networks = append(listOutput.Networks, ListCommandOutputItem{
			Id:             resp.GetId(),
			Name:           resp.GetName(),
			Transport:      transport,
			NatEnabled:     resp.GetNatEnabled(),
			Subnet:         resp.GetSubnet(),
			IpamMode:       ipamMode,
			DnsMode:        dnsMode,
			DnsNameservers: resp.GetDnsNameservers(),
			NodeId:         resp.GetNodeId(),
			Status:         status,
			StatusError:    resp.StatusError,
		})
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
