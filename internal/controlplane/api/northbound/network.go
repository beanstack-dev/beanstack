package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/commands"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/queries"
	"beanstack/internal/shared/interceptors"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type NetworkServiceServer struct {
	northboundconnect.UnimplementedNetworkServiceHandler
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (s *NetworkServiceServer) mediator(ctx context.Context) mediatr.Mediator {
	return ioc.GetDependency[mediatr.Mediator](interceptors.GetScope(ctx))
}

func (s *NetworkServiceServer) CreateNetwork(ctx context.Context, req *connect.Request[northbound.CreateNetworkRequest]) (*connect.Response[northbound.CreateNetworkResponse], error) {
	command, err := createNetworkCommandOf(req.Msg)
	if err != nil {
		return nil, err
	}

	result, err := mediatr.Send[commands.CreateNetworkResult](ctx, s.mediator(ctx), command)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.CreateNetworkResponse{
		Id: result.ID.String(),
	}), nil
}

func (s *NetworkServiceServer) ModifyNetwork(ctx context.Context, req *connect.Request[northbound.ModifyNetworkRequest]) (*connect.Response[northbound.ModifyNetworkResponse], error) {
	command, err := modifyNetworkCommandOf(req.Msg)
	if err != nil {
		return nil, err
	}

	_, err = mediatr.Send[commands.ModifyNetworkResult](ctx, s.mediator(ctx), command)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.ModifyNetworkResponse{}), nil
}

func (s *NetworkServiceServer) DeleteNetwork(ctx context.Context, req *connect.Request[northbound.DeleteNetworkRequest]) (*connect.Response[northbound.DeleteNetworkResponse], error) {
	_, err := mediatr.Send[commands.DeleteNetworkResult](ctx, s.mediator(ctx), commands.DeleteNetworkCommand{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DeleteNetworkResponse{}), nil
}

func (s *NetworkServiceServer) ListNetworks(ctx context.Context, _ *connect.Request[northbound.ListNetworksRequest], stream *connect.ServerStream[northbound.ListNetworksResponse]) error {
	result, err := mediatr.Send[queries.ListNetworksResult](ctx, s.mediator(ctx), queries.ListNetworksQuery{})
	if err != nil {
		return err
	}

	for _, network := range result.Networks {
		resp, err := listNetworksResponseOf(network)
		if err != nil {
			return err
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending network: %w", err)
		}
	}

	return nil
}

func (s *NetworkServiceServer) InspectNetwork(ctx context.Context, req *connect.Request[northbound.InspectNetworkRequest]) (*connect.Response[northbound.InspectNetworkResponse], error) {
	result, err := mediatr.Send[queries.InspectNetworkResult](ctx, s.mediator(ctx), queries.InspectNetworkQuery{
		Identifier: req.Msg.GetIdentifier(),
	})
	if err != nil {
		return nil, err
	}

	resp, err := inspectNetworkResponseOf(result.Network)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(resp), nil
}

func createNetworkCommandOf(req *northbound.CreateNetworkRequest) (commands.CreateNetworkCommand, error) {
	id, name, err := ParseIDAndName(req.GetId(), req.GetName())
	if err != nil {
		return commands.CreateNetworkCommand{}, err
	}

	transport, err := networkTransportOf(req)
	if err != nil {
		return commands.CreateNetworkCommand{}, err
	}

	ipamMode, err := ipamModeOf(req.GetIpamMode())
	if err != nil {
		return commands.CreateNetworkCommand{}, err
	}

	dnsMode, err := dnsModeOf(req.GetDnsMode())
	if err != nil {
		return commands.CreateNetworkCommand{}, err
	}

	return commands.CreateNetworkCommand{
		ID:             id,
		Name:           name,
		Transport:      transport,
		NatEnabled:     req.GetNatEnabled(),
		Subnet:         req.GetSubnet(),
		IpamMode:       ipamMode,
		DNSMode:        dnsMode,
		DNSNameservers: req.GetDnsNameservers(),
		Node:           req.GetNode(),
	}, nil
}

func networkTransportOf(req *northbound.CreateNetworkRequest) (commands.NetworkTransport, error) {
	switch transport := req.GetTransport().(type) {
	case *northbound.CreateNetworkRequest_Vlan:
		return commands.VlanTransport{VlanID: transport.Vlan.GetVlanId()}, nil

	case *northbound.CreateNetworkRequest_Local:
		return commands.LocalTransport{}, nil

	case *northbound.CreateNetworkRequest_Vxlan:
		switch transport.Vxlan.GetFdb().(type) {
		case *northbound.VxlanTransport_Vtep:
			return commands.VxlanVtepTransport{}, nil

		case *northbound.VxlanTransport_Evpn:
			return commands.VxlanEvpnTransport{}, nil

		default:
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("vxlan transport requires an fdb mode (vtep or evpn) to be set"))
		}

	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("transport must be specified"))
	}
}

func modifyNetworkCommandOf(req *northbound.ModifyNetworkRequest) (commands.ModifyNetworkCommand, error) {
	command := commands.ModifyNetworkCommand{
		Identifier: req.GetIdentifier(),
		Name:       req.Name,
	}

	if req.GetDns() == nil {
		return command, nil
	}

	dnsMode, err := dnsModeOf(req.GetDns().GetDnsMode())
	if err != nil {
		return commands.ModifyNetworkCommand{}, err
	}

	command.DNS = &commands.ModifyNetworkDNS{
		Mode:        dnsMode,
		Nameservers: req.GetDns().GetDnsNameservers(),
	}

	return command, nil
}

func listNetworksResponseOf(network *models.Network) (*northbound.ListNetworksResponse, error) {
	ipamMode, err := ipamModeProtoOf(network.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeProtoOf(network.GetDNSMode())
	if err != nil {
		return nil, err
	}

	status, err := networkStatusProtoOf(network.GetStatus())
	if err != nil {
		return nil, err
	}

	resp := &northbound.ListNetworksResponse{
		Id:             network.GetID().String(),
		Name:           network.GetName(),
		NatEnabled:     network.GetNatEnabled(),
		Subnet:         network.GetSubnet(),
		IpamMode:       ipamMode,
		DnsMode:        dnsMode,
		DnsNameservers: network.GetDNSNameservers(),
		NodeId:         networkNodeIDOf(network),
		Status:         status,
		StatusError:    network.GetStatusError(),
	}

	switch details := network.GetDetails().(type) {
	case *models.VlanDetails:
		resp.Transport = &northbound.ListNetworksResponse_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: details.VlanID},
		}

	case *models.VxlanVtepDetails:
		resp.Transport = &northbound.ListNetworksResponse_Vxlan{
			Vxlan: &northbound.VxlanTransport{
				Fdb: &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}},
			},
		}

	case *models.VxlanEvpnDetails:
		resp.Transport = &northbound.ListNetworksResponse_Vxlan{
			Vxlan: &northbound.VxlanTransport{
				Fdb: &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}},
			},
		}

	case *models.LocalDetails:
		resp.Transport = &northbound.ListNetworksResponse_Local{
			Local: &northbound.LocalTransport{},
		}

	default:
		return nil, fmt.Errorf("unknown network details type for network %s", network.GetID())
	}

	return resp, nil
}

func inspectNetworkResponseOf(network *models.Network) (*northbound.InspectNetworkResponse, error) {
	ipamMode, err := ipamModeProtoOf(network.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeProtoOf(network.GetDNSMode())
	if err != nil {
		return nil, err
	}

	status, err := networkStatusProtoOf(network.GetStatus())
	if err != nil {
		return nil, err
	}

	resp := &northbound.InspectNetworkResponse{
		Id:             network.GetID().String(),
		Name:           network.GetName(),
		NatEnabled:     network.GetNatEnabled(),
		Subnet:         network.GetSubnet(),
		IpamMode:       ipamMode,
		DnsMode:        dnsMode,
		DnsNameservers: network.GetDNSNameservers(),
		NodeId:         networkNodeIDOf(network),
		Status:         status,
		StatusError:    network.GetStatusError(),
	}

	switch details := network.GetDetails().(type) {
	case *models.VlanDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: details.VlanID},
		}

	case *models.VxlanVtepDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vxlan{
			Vxlan: &northbound.VxlanTransport{
				Fdb: &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}},
			},
		}

	case *models.VxlanEvpnDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vxlan{
			Vxlan: &northbound.VxlanTransport{
				Fdb: &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}},
			},
		}

	case *models.LocalDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Local{
			Local: &northbound.LocalTransport{},
		}

	default:
		return nil, fmt.Errorf("unknown network details type for network %s", network.GetID())
	}

	return resp, nil
}

func networkNodeIDOf(network *models.Network) string {
	if network.GetNodeID() == nil {
		return ""
	}

	return network.GetNodeID().String()
}

func ipamModeOf(mode types.IpamMode) (models.IpamMode, error) {
	switch mode {
	case types.IpamMode_IPAM_MODE_AUTO:
		return models.IpamModeAuto, nil

	case types.IpamMode_IPAM_MODE_MANUAL:
		return models.IpamModeManual, nil

	case types.IpamMode_IPAM_MODE_UNMANAGED:
		return models.IpamModeUnmanaged, nil

	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func ipamModeProtoOf(mode models.IpamMode) (types.IpamMode, error) {
	switch mode {
	case models.IpamModeAuto:
		return types.IpamMode_IPAM_MODE_AUTO, nil
	case models.IpamModeManual:
		return types.IpamMode_IPAM_MODE_MANUAL, nil
	case models.IpamModeUnmanaged:
		return types.IpamMode_IPAM_MODE_UNMANAGED, nil
	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func dnsModeOf(mode types.DnsMode) (models.DNSMode, error) {
	switch mode {
	case types.DnsMode_DNS_MODE_DEFAULT:
		return models.DNSModeDefault, nil

	case types.DnsMode_DNS_MODE_NONE:
		return models.DNSModeNone, nil

	case types.DnsMode_DNS_MODE_CUSTOM:
		return models.DNSModeCustom, nil

	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func dnsModeProtoOf(mode models.DNSMode) (types.DnsMode, error) {
	switch mode {
	case models.DNSModeDefault:
		return types.DnsMode_DNS_MODE_DEFAULT, nil
	case models.DNSModeNone:
		return types.DnsMode_DNS_MODE_NONE, nil
	case models.DNSModeCustom:
		return types.DnsMode_DNS_MODE_CUSTOM, nil
	default:
		return 0, fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func networkStatusProtoOf(status models.NetworkStatus) (types.NetworkStatus, error) {
	switch status {
	case models.NetworkStatusReady:
		return types.NetworkStatus_NETWORK_STATUS_READY, nil

	case models.NetworkStatusPending:
		return types.NetworkStatus_NETWORK_STATUS_PENDING, nil

	default:
		return 0, fmt.Errorf("unknown network status: %s", status)
	}
}
