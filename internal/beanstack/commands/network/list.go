package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/output"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"connectrpc.com/connect"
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
		dns := network.DNSMode
		if len(network.DNSNameservers) > 0 {
			dns = fmt.Sprintf("%s(%s)", network.DNSMode, strings.Join(network.DNSNameservers, ","))
		}

		tw.AppendRow(table.Row{network.ID, network.Name, network.Transport, network.NatEnabled, network.Subnet, network.IpamMode, dns, network.Status})
	}

	tw.Render()

	return nil
}

func (l ListCommandOutput) FormatJSON(writer io.Writer) error {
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
	ID             string   `json:"id" yaml:"id"`
	Name           string   `json:"name" yaml:"name"`
	Transport      string   `json:"transport" yaml:"transport"`
	NatEnabled     bool     `json:"nat_enabled" yaml:"nat_enabled"`
	Subnet         string   `json:"subnet" yaml:"subnet"`
	IpamMode       string   `json:"ipam_mode" yaml:"ipam_mode"`
	DNSMode        string   `json:"dns_mode" yaml:"dns_mode"`
	DNSNameservers []string `json:"dns_nameservers" yaml:"dns_nameservers"`
	NodeID         string   `json:"node_id,omitempty" yaml:"node_id,omitempty"`
	Status         string   `json:"status" yaml:"status"`
	StatusError    *string  `json:"status_error,omitempty" yaml:"status_error,omitempty"`
}

func formatIpamMode(mode types.IpamMode) (string, error) {
	switch mode {
	case types.IpamMode_IPAM_MODE_AUTO:
		return "auto", nil
	case types.IpamMode_IPAM_MODE_MANUAL:
		return "manual", nil
	case types.IpamMode_IPAM_MODE_UNMANAGED:
		return "unmanaged", nil
	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func formatDNSMode(mode types.DnsMode) (string, error) {
	switch mode {
	case types.DnsMode_DNS_MODE_DEFAULT:
		return "default", nil
	case types.DnsMode_DNS_MODE_NONE:
		return "none", nil
	case types.DnsMode_DNS_MODE_CUSTOM:
		return "custom", nil
	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func formatNetworkStatus(status types.NetworkStatus) (string, error) {
	switch status {
	case types.NetworkStatus_NETWORK_STATUS_READY:
		return "ready", nil
	case types.NetworkStatus_NETWORK_STATUS_PENDING:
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

	client := northboundconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	stream, err := client.ListNetworks(ctx, connect.NewRequest(&northbound.ListNetworksRequest{}))
	if err != nil {
		return fmt.Errorf("calling northbound list networks endpoint: %w", err)
	}
	defer logging.CloseAndLog(ctx, stream, "ListNetworks stream")

	listOutput := ListCommandOutput{
		Networks: make([]ListCommandOutputItem, 0),
	}

	for stream.Receive() {
		resp := stream.Msg()

		ipamMode, err := formatIpamMode(resp.GetIpamMode())
		if err != nil {
			return err
		}

		dnsMode, err := formatDNSMode(resp.GetDnsMode())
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
			ID:             resp.GetId(),
			Name:           resp.GetName(),
			Transport:      transport,
			NatEnabled:     resp.GetNatEnabled(),
			Subnet:         resp.GetSubnet(),
			IpamMode:       ipamMode,
			DNSMode:        dnsMode,
			DNSNameservers: resp.GetDnsNameservers(),
			NodeID:         resp.GetNodeId(),
			Status:         status,
			StatusError:    resp.StatusError,
		})
	}

	err = stream.Err()
	if err != nil {
		return fmt.Errorf("receiving northbound list networks response: %w", err)
	}

	output.WriteOutput(listOutput, commands.GlobalFlags.OutputFormat)

	return nil
}
