package network

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/beanstack/commands"
	"beanstack/internal/beanstack/config"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/cliError"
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

type InspectCommandOutput struct {
	ListCommandOutputItem
}

func (i InspectCommandOutput) FormatPlain(writer io.Writer) error {
	tw := table.NewWriter()
	tw.SetStyle(commands.GlobalFlags.GetTableStyle())
	tw.SetOutputMirror(writer)

	tw.AppendHeader(table.Row{"Field", "Value"})
	tw.AppendRow(table.Row{"ID", i.ID})
	tw.AppendRow(table.Row{"Name", i.Name})
	tw.AppendRow(table.Row{"Transport", i.Transport})
	tw.AppendRow(table.Row{"NAT", i.NatEnabled})
	tw.AppendRow(table.Row{"Subnet", i.Subnet})
	tw.AppendRow(table.Row{"IPAM", i.IpamMode})
	tw.AppendRow(table.Row{"DNS Mode", i.DNSMode})
	tw.AppendRow(table.Row{"DNS Nameservers", strings.Join(i.DNSNameservers, ",")})
	tw.AppendRow(table.Row{"Node ID", i.NodeID})
	tw.AppendRow(table.Row{"Status", i.Status})

	statusError := ""
	if i.StatusError != nil {
		statusError = *i.StatusError
	}

	tw.AppendRow(table.Row{"Status Error", statusError})

	tw.Render()

	return nil
}

func (i InspectCommandOutput) FormatJSON(writer io.Writer) error {
	err := json.NewEncoder(writer).Encode(i.ListCommandOutputItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func (i InspectCommandOutput) FormatYaml(writer io.Writer) error {
	err := yaml.NewEncoder(writer).Encode(i.ListCommandOutputItem)
	if err != nil {
		return fmt.Errorf("encoding output: %w", err)
	}

	return nil
}

func formatInspectTransport(resp *northbound.InspectNetworkResponse) (string, error) {
	switch transport := resp.GetTransport().(type) {
	case *northbound.InspectNetworkResponse_Vlan:
		return fmt.Sprintf("vlan(%d)", transport.Vlan.GetVlanId()), nil

	case *northbound.InspectNetworkResponse_Local:
		return "local", nil

	case *northbound.InspectNetworkResponse_Vxlan:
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

func networkItemOfInspectResponse(resp *northbound.InspectNetworkResponse) (ListCommandOutputItem, error) {
	transport, err := formatInspectTransport(resp)
	if err != nil {
		return ListCommandOutputItem{}, err
	}

	ipamMode, err := formatIpamMode(resp.GetIpamMode())
	if err != nil {
		return ListCommandOutputItem{}, err
	}

	dnsMode, err := formatDNSMode(resp.GetDnsMode())
	if err != nil {
		return ListCommandOutputItem{}, err
	}

	status, err := formatNetworkStatus(resp.GetStatus())
	if err != nil {
		return ListCommandOutputItem{}, err
	}

	return ListCommandOutputItem{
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
	}, nil
}

func InspectCommand() *cli.Command {
	return &cli.Command{
		Name:      "inspect",
		Usage:     "show a beanstack network",
		ArgsUsage: "<identifier>",
		Action:    inspectCmd,
		Suggest:   true,
	}
}

func inspectCmd(ctx context.Context, cmd *cli.Command) error {
	identifier := cmd.Args().First()
	if identifier == "" {
		return cliError.NewUsageError(cmd, "identifier is required")
	}

	conn, err := config.Dial()
	if err != nil {
		return err
	}
	defer logging.CloseAndLog(ctx, conn, "control plane connection")

	client := northboundconnect.NewNetworkServiceClient(conn.HTTPClient, conn.BaseURL, conn.Options)

	resp, err := client.InspectNetwork(ctx, connect.NewRequest(&northbound.InspectNetworkRequest{Identifier: identifier}))
	if err != nil {
		return fmt.Errorf("calling northbound inspect network endpoint: %w", err)
	}

	item, err := networkItemOfInspectResponse(resp.Msg)
	if err != nil {
		return err
	}

	output.WriteOutput(InspectCommandOutput{ListCommandOutputItem: item}, commands.GlobalFlags.OutputFormat)

	return nil
}
