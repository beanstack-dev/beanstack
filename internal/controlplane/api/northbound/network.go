package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

const localSegmentIDOffset = uint32(4095)

type NetworkServiceServer struct {
	northboundconnect.UnimplementedNetworkServiceHandler
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (s *NetworkServiceServer) CreateNetwork(ctx context.Context, req *connect.Request[northbound.CreateNetworkRequest]) (*connect.Response[northbound.CreateNetworkResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	id, name, err := ParseIDAndName(req.Msg.Id, req.Msg.Name)
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	details, afterInsert, err := s.buildNetworkDetails(ctx, scope, dbContext, id, req.Msg)
	if err != nil {
		return nil, err
	}

	ipamMode, err := ipamModeOf(req.Msg.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeOf(req.Msg.GetDnsMode())
	if err != nil {
		return nil, err
	}

	nodeID, err := resolveNetworkNode(ctx, scope, dbContext, details, req.Msg.GetNode())
	if err != nil {
		return nil, err
	}

	network := repositories.NewNetwork(
		id,
		name,
		details, req.Msg.
			GetNatEnabled(), req.Msg.
			GetSubnet(), ipamMode,
		dnsMode, req.Msg.
			GetDnsNameservers(), nodeID,
	)
	dbContext.Networks().Insert(network)

	afterInsert()

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&northbound.CreateNetworkResponse{
		Id: network.GetID().String(),
	}), nil
}

func ipamModeOf(mode types.IpamMode) (repositories.IpamMode, error) {
	switch mode {
	case types.IpamMode_IPAM_MODE_AUTO:
		return repositories.IpamModeAuto, nil

	case types.IpamMode_IPAM_MODE_MANUAL:
		return repositories.IpamModeManual, nil

	case types.IpamMode_IPAM_MODE_UNMANAGED:
		return repositories.IpamModeUnmanaged, nil

	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func ipamModeProtoOf(mode repositories.IpamMode) (types.IpamMode, error) {
	switch mode {
	case repositories.IpamModeAuto:
		return types.IpamMode_IPAM_MODE_AUTO, nil
	case repositories.IpamModeManual:
		return types.IpamMode_IPAM_MODE_MANUAL, nil
	case repositories.IpamModeUnmanaged:
		return types.IpamMode_IPAM_MODE_UNMANAGED, nil
	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func dnsModeOf(mode types.DnsMode) (repositories.DNSMode, error) {
	switch mode {
	case types.DnsMode_DNS_MODE_DEFAULT:
		return repositories.DNSModeDefault, nil

	case types.DnsMode_DNS_MODE_NONE:
		return repositories.DNSModeNone, nil

	case types.DnsMode_DNS_MODE_CUSTOM:
		return repositories.DNSModeCustom, nil

	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func dnsModeProtoOf(mode repositories.DNSMode) (types.DnsMode, error) {
	switch mode {
	case repositories.DNSModeDefault:
		return types.DnsMode_DNS_MODE_DEFAULT, nil
	case repositories.DNSModeNone:
		return types.DnsMode_DNS_MODE_NONE, nil
	case repositories.DNSModeCustom:
		return types.DnsMode_DNS_MODE_CUSTOM, nil
	default:
		return 0, fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func resolveNetworkNode(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	details repositories.NetworkDetails,
	nodeIdentifier string,
) (*uuid.UUID, error) {
	_, isLocalTransport := details.(*repositories.LocalDetails)

	if !isLocalTransport {
		if nodeIdentifier != "" {
			return nil, errors.New("a node is only valid for local transport networks")
		}

		return nil, nil
	}

	if nodeIdentifier != "" {
		identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

		nodeID, err := identifierCache.NodeID(ctx, nodeIdentifier)
		if err != nil {
			return nil, fmt.Errorf("getting node id: %w", err)
		}

		return pointer.To(nodeID), nil
	}

	nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
	if err != nil {
		return nil, fmt.Errorf("listing nodes: %w", err)
	}

	switch len(nodes) {
	case 0:
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has no node to place a local network on"))

	case 1:
		return pointer.To(nodes[0].GetID()), nil

	default:
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has more than one node, a local network needs a node"))
	}
}

func (s *NetworkServiceServer) buildNetworkDetails(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	networkID uuid.UUID,
	req *northbound.CreateNetworkRequest,
) (repositories.NetworkDetails, func(), error) {
	switch transport := req.GetTransport().(type) {
	case *northbound.CreateNetworkRequest_Vlan:
		return repositories.NewVlanDetails(transport.Vlan.GetVlanId()), func() {}, nil

	case *northbound.CreateNetworkRequest_Local:
		vni, err := s.reserveVni(ctx, scope)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving segment id: %w", err)
		}

		confirm := func() {
			vni.SetNetworkID(pointer.To(networkID))
			dbContext.Vnis().Update(vni)
		}

		return repositories.NewLocalDetails(localSegmentIDOffset + vni.GetVni()), confirm, nil

	case *northbound.CreateNetworkRequest_Vxlan:
		vni, err := s.reserveVni(ctx, scope)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving vni: %w", err)
		}

		confirm := func() {
			vni.SetNetworkID(pointer.To(networkID))
			dbContext.Vnis().Update(vni)
		}

		switch transport.Vxlan.GetFdb().(type) {
		case *northbound.VxlanTransport_Vtep:
			return repositories.NewVxlanVtepDetails(vni.GetVni()), confirm, nil

		case *northbound.VxlanTransport_Evpn:
			return repositories.NewVxlanEvpnDetails(vni.GetVni()), confirm, nil

		default:
			return nil, nil, errors.New("vxlan transport requires an fdb mode (vtep or evpn) to be set")
		}

	default:
		return nil, nil, errors.New("transport must be specified")
	}
}

func (s *NetworkServiceServer) reserveVni(ctx context.Context, scope *ioc.DependencyProvider) (*repositories.Vni, error) {
	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vni, err := dbContext.Vnis().FindFree(ctx)
	if err != nil {
		return nil, fmt.Errorf("finding free vni: %w", err)
	}

	if vni == nil {
		next, err := dbContext.Vnis().GetNextVni(ctx)
		if err != nil {
			return nil, fmt.Errorf("getting next vni: %w", err)
		}

		vni = repositories.NewVni(next)
		dbContext.Vnis().Insert(vni)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return vni, nil
}

func (s *NetworkServiceServer) ModifyNetwork(ctx context.Context, req *connect.Request[northbound.ModifyNetworkRequest]) (*connect.Response[northbound.ModifyNetworkResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, req.Msg.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting network id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("network not found: %w", err)
	}

	if req.Msg.Name != nil && *req.Msg.Name != network.GetName() {
		hasAdapters, err := dbContext.NetworkAdapters().Any(ctx, repositories.NewNetworkAdapterFilter().WithNetworkID(id))
		if err != nil {
			return nil, fmt.Errorf("listing network adapters: %w", err)
		}

		if hasAdapters {
			return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("network %q has attached instances, renaming requires an empty network", network.GetName()))
		}

		network.SetName(*req.Msg.Name)
	}

	if req.Msg.GetDns() != nil {
		dnsMode, err := dnsModeOf(req.Msg.GetDns().GetDnsMode())
		if err != nil {
			return nil, err
		}

		if network.GetIpamMode() == repositories.IpamModeUnmanaged && dnsMode != repositories.DNSModeDefault {
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("dns_mode must be DNS_MODE_DEFAULT on an unmanaged network, beanstack owns no addressing there"))
		}

		if dnsMode == repositories.DNSModeCustom && network.GetSubnet() == "" {
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("dns_mode DNS_MODE_CUSTOM needs a network with a subnet"))
		}

		dnsChanged := network.GetDNSMode() != dnsMode || !slices.Equal(network.GetDNSNameservers(), req.Msg.GetDns().GetDnsNameservers())

		network.SetDNSMode(dnsMode)
		network.SetDNSNameservers(req.Msg.GetDns().GetDnsNameservers())

		if dnsChanged {
			network.SetStatus(repositories.NetworkStatusPending)
			network.SetStatusError(nil)
		}
	}

	dbContext.Networks().Update(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	if network.GetStatus() == repositories.NetworkStatusPending {
		r := ioc.GetDependency[reconciler.Reconciler](scope)
		r.ReconcileNetwork(ctx, network.GetID())
	}

	return connect.NewResponse(&northbound.ModifyNetworkResponse{}), nil
}

func networkStatusProtoOf(status repositories.NetworkStatus) (types.NetworkStatus, error) {
	switch status {
	case repositories.NetworkStatusReady:
		return types.NetworkStatus_NETWORK_STATUS_READY, nil

	case repositories.NetworkStatusPending:
		return types.NetworkStatus_NETWORK_STATUS_PENDING, nil

	default:
		return 0, fmt.Errorf("unknown network status: %s", status)
	}
}

func (s *NetworkServiceServer) DeleteNetwork(ctx context.Context, req *connect.Request[northbound.DeleteNetworkRequest]) (*connect.Response[northbound.DeleteNetworkResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, req.Msg.Identifier)
	if err != nil {
		return nil, fmt.Errorf("getting network id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("network not found: %w", err)
	}

	dbContext.Networks().Delete(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&northbound.DeleteNetworkResponse{}), nil
}

func (s *NetworkServiceServer) ListNetworks(ctx context.Context, _ *connect.Request[northbound.ListNetworksRequest], stream *connect.ServerStream[northbound.ListNetworksResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter())
	if err != nil {
		return fmt.Errorf("getting networks: %w", err)
	}

	for _, network := range networks {
		ipamMode, err := ipamModeProtoOf(network.GetIpamMode())
		if err != nil {
			return err
		}

		dnsMode, err := dnsModeProtoOf(network.GetDNSMode())
		if err != nil {
			return err
		}

		status, err := networkStatusProtoOf(network.GetStatus())
		if err != nil {
			return err
		}

		nodeID := ""
		if network.GetNodeID() != nil {
			nodeID = network.GetNodeID().String()
		}

		resp := &northbound.ListNetworksResponse{
			Id:             network.GetID().String(),
			Name:           network.GetName(),
			NatEnabled:     network.GetNatEnabled(),
			Subnet:         network.GetSubnet(),
			IpamMode:       ipamMode,
			DnsMode:        dnsMode,
			DnsNameservers: network.GetDNSNameservers(),
			NodeId:         nodeID,
			Status:         status,
			StatusError:    network.GetStatusError(),
		}

		switch details := network.GetDetails().(type) {
		case *repositories.VlanDetails:
			resp.Transport = &northbound.ListNetworksResponse_Vlan{
				Vlan: &northbound.VlanTransport{VlanId: details.VlanID},
			}

		case *repositories.VxlanVtepDetails:
			resp.Transport = &northbound.ListNetworksResponse_Vxlan{
				Vxlan: &northbound.VxlanTransport{
					Fdb: &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}},
				},
			}

		case *repositories.VxlanEvpnDetails:
			resp.Transport = &northbound.ListNetworksResponse_Vxlan{
				Vxlan: &northbound.VxlanTransport{
					Fdb: &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}},
				},
			}

		case *repositories.LocalDetails:
			resp.Transport = &northbound.ListNetworksResponse_Local{
				Local: &northbound.LocalTransport{},
			}

		default:
			return fmt.Errorf("unknown network details type for network %s", network.GetID())
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending network: %w", err)
		}
	}

	return nil
}

func (s *NetworkServiceServer) InspectNetwork(ctx context.Context, req *connect.Request[northbound.InspectNetworkRequest]) (*connect.Response[northbound.InspectNetworkResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, req.Msg.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting network id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("network not found: %w", err)
	}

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

	nodeID := ""
	if network.GetNodeID() != nil {
		nodeID = network.GetNodeID().String()
	}

	resp := &northbound.InspectNetworkResponse{
		Id:             network.GetID().String(),
		Name:           network.GetName(),
		NatEnabled:     network.GetNatEnabled(),
		Subnet:         network.GetSubnet(),
		IpamMode:       ipamMode,
		DnsMode:        dnsMode,
		DnsNameservers: network.GetDNSNameservers(),
		NodeId:         nodeID,
		Status:         status,
		StatusError:    network.GetStatusError(),
	}

	switch details := network.GetDetails().(type) {
	case *repositories.VlanDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: details.VlanID},
		}

	case *repositories.VxlanVtepDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vxlan{
			Vxlan: &northbound.VxlanTransport{
				Fdb: &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}},
			},
		}

	case *repositories.VxlanEvpnDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vxlan{
			Vxlan: &northbound.VxlanTransport{
				Fdb: &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}},
			},
		}

	case *repositories.LocalDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Local{
			Local: &northbound.LocalTransport{},
		}

	default:
		return nil, fmt.Errorf("unknown network details type for network %s", network.GetID())
	}

	return connect.NewResponse(resp), nil
}
