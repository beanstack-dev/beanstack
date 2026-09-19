package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

const localSegmentIdOffset = uint32(4095)

type NetworkServiceServer struct {
	northbound.UnimplementedNetworkServiceServer
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (s *NetworkServiceServer) CreateNetwork(ctx context.Context, req *northbound.CreateNetworkRequest) (*northbound.CreateNetworkResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	id, name, err := ParseIdAndName(req.Id, req.Name)
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	details, afterInsert, err := s.buildNetworkDetails(ctx, scope, dbContext, id, req)
	if err != nil {
		return nil, err
	}

	ipamMode, err := ipamModeOf(req.GetIpamMode())
	if err != nil {
		return nil, err
	}

	dnsMode, err := dnsModeOf(req.GetDnsMode())
	if err != nil {
		return nil, err
	}

	nodeId, err := resolveNetworkNode(ctx, scope, dbContext, details, req.GetNode())
	if err != nil {
		return nil, err
	}

	network := repositories.NewNetwork(
		id,
		name,
		details,
		req.GetNatEnabled(),
		req.GetSubnet(),
		ipamMode,
		dnsMode,
		req.GetDnsNameservers(),
		nodeId,
	)
	dbContext.Networks().Insert(network)

	afterInsert()

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.CreateNetworkResponse{
		Id: network.GetId().String(),
	}, nil
}

func ipamModeOf(mode types.IpamMode) (repositories.IpamMode, error) {
	switch mode {
	case types.IpamMode_IpamAuto:
		return repositories.IpamModeAuto, nil

	case types.IpamMode_IpamManual:
		return repositories.IpamModeManual, nil

	case types.IpamMode_IpamUnmanaged:
		return repositories.IpamModeUnmanaged, nil

	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func ipamModeProtoOf(mode repositories.IpamMode) (types.IpamMode, error) {
	switch mode {
	case repositories.IpamModeAuto:
		return types.IpamMode_IpamAuto, nil
	case repositories.IpamModeManual:
		return types.IpamMode_IpamManual, nil
	case repositories.IpamModeUnmanaged:
		return types.IpamMode_IpamUnmanaged, nil
	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func dnsModeOf(mode types.DnsMode) (repositories.DnsMode, error) {
	switch mode {
	case types.DnsMode_DnsDefault:
		return repositories.DnsModeDefault, nil

	case types.DnsMode_DnsNone:
		return repositories.DnsModeNone, nil

	case types.DnsMode_DnsCustom:
		return repositories.DnsModeCustom, nil

	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func dnsModeProtoOf(mode repositories.DnsMode) (types.DnsMode, error) {
	switch mode {
	case repositories.DnsModeDefault:
		return types.DnsMode_DnsDefault, nil
	case repositories.DnsModeNone:
		return types.DnsMode_DnsNone, nil
	case repositories.DnsModeCustom:
		return types.DnsMode_DnsCustom, nil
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
		nodeId, err := identifierCache.NodeId(ctx, nodeIdentifier)
		if err != nil {
			return nil, fmt.Errorf("getting node id: %w", err)
		}

		node, err := dbContext.Nodes().First(ctx, repositories.NewNodeFilter().WithId(nodeId))
		if err != nil {
			return nil, fmt.Errorf("getting node: %w", err)
		}

		return pointer.To(node.GetId()), nil
	}

	nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
	if err != nil {
		return nil, fmt.Errorf("listing nodes: %w", err)
	}

	if len(nodes) != 1 {
		return nil, errors.New("a local transport network needs an explicit --node when the cluster has more than one node")
	}

	return pointer.To(nodes[0].GetId()), nil
}

func (s *NetworkServiceServer) buildNetworkDetails(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	networkId uuid.UUID,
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
			vni.SetNetworkId(pointer.To(networkId))
			dbContext.Vnis().Update(vni)
		}

		return repositories.NewLocalDetails(localSegmentIdOffset + vni.GetVni()), confirm, nil

	case *northbound.CreateNetworkRequest_Vxlan:
		vni, err := s.reserveVni(ctx, scope)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving vni: %w", err)
		}

		confirm := func() {
			vni.SetNetworkId(pointer.To(networkId))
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
	defer utils.IgnoreError(innerScope.Close)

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

func (s *NetworkServiceServer) ModifyNetwork(ctx context.Context, req *northbound.ModifyNetworkRequest) (*northbound.ModifyNetworkResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.NetworkId(ctx, req.GetIdentifier())
	if err != nil {
		return nil, fmt.Errorf("getting network id: %w", err)
	}
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("network not found: %w", err)
	}

	if req.Name != nil && *req.Name != network.GetName() {
		hasAdapters, err := dbContext.NetworkAdapters().Any(ctx, repositories.NewNetworkAdapterFilter().WithNetworkId(id))
		if err != nil {
			return nil, fmt.Errorf("listing network adapters: %w", err)
		}
		if hasAdapters {
			return nil, fmt.Errorf("network %q has attached instances, renaming requires an empty network", network.GetName())
		}

		network.SetName(*req.Name)
	}

	if req.GetDns() != nil {
		dnsMode, err := dnsModeOf(req.GetDns().GetDnsMode())
		if err != nil {
			return nil, err
		}

		if network.GetIpamMode() == repositories.IpamModeUnmanaged && dnsMode != repositories.DnsModeDefault {
			return nil, fmt.Errorf("dns_mode must be default on an unmanaged network, beanstack owns no addressing there")
		}
		if dnsMode == repositories.DnsModeCustom && network.GetSubnet() == "" {
			return nil, fmt.Errorf("dns_mode cannot be custom on a network without a subnet, nameservers are delivered via dhcp which needs a subnet")
		}

		dnsChanged := network.GetDnsMode() != dnsMode || !slices.Equal(network.GetDnsNameservers(), req.GetDns().GetDnsNameservers())

		network.SetDnsMode(dnsMode)
		network.SetDnsNameservers(req.GetDns().GetDnsNameservers())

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
		r.ReconcileNetwork(network.GetId())
	}

	return &northbound.ModifyNetworkResponse{}, nil
}

func networkStatusProtoOf(status repositories.NetworkStatus) (types.NetworkStatus, error) {
	switch status {
	case repositories.NetworkStatusReady:
		return types.NetworkStatus_NetworkStatusReady, nil

	case repositories.NetworkStatusPending:
		return types.NetworkStatus_NetworkStatusPending, nil

	default:
		return 0, fmt.Errorf("unknown network status: %s", status)
	}
}

func (s *NetworkServiceServer) DeleteNetwork(ctx context.Context, req *northbound.DeleteNetworkRequest) (*northbound.DeleteNetworkResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.NetworkId(ctx, req.Identifier)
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

	return &northbound.DeleteNetworkResponse{}, nil

}

func (s *NetworkServiceServer) ListNetworks(_ *northbound.ListNetworksRequest, stream northbound.NetworkService_ListNetworksServer) error {
	ctx := stream.Context()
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

		dnsMode, err := dnsModeProtoOf(network.GetDnsMode())
		if err != nil {
			return err
		}

		status, err := networkStatusProtoOf(network.GetStatus())
		if err != nil {
			return err
		}

		nodeId := ""
		if network.GetNodeId() != nil {
			nodeId = network.GetNodeId().String()
		}

		resp := &northbound.ListNetworksResponse{
			Id:             network.GetId().String(),
			Name:           network.GetName(),
			NatEnabled:     network.GetNatEnabled(),
			Subnet:         network.GetSubnet(),
			IpamMode:       ipamMode,
			DnsMode:        dnsMode,
			DnsNameservers: network.GetDnsNameservers(),
			NodeId:         nodeId,
			Status:         status,
			StatusError:    network.GetStatusError(),
		}

		switch details := network.GetDetails().(type) {
		case *repositories.VlanDetails:
			resp.Transport = &northbound.ListNetworksResponse_Vlan{
				Vlan: &northbound.VlanTransport{VlanId: details.VlanId},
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
			return fmt.Errorf("unknown network details type for network %s", network.GetId())
		}

		err = stream.Send(resp)
		if err != nil {
			return fmt.Errorf("sending network: %w", err)
		}
	}

	return nil
}

func (s *NetworkServiceServer) InspectNetwork(ctx context.Context, req *northbound.InspectNetworkRequest) (*northbound.InspectNetworkResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.NetworkId(ctx, req.GetIdentifier())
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

	dnsMode, err := dnsModeProtoOf(network.GetDnsMode())
	if err != nil {
		return nil, err
	}

	status, err := networkStatusProtoOf(network.GetStatus())
	if err != nil {
		return nil, err
	}

	nodeId := ""
	if network.GetNodeId() != nil {
		nodeId = network.GetNodeId().String()
	}

	resp := &northbound.InspectNetworkResponse{
		Id:             network.GetId().String(),
		Name:           network.GetName(),
		NatEnabled:     network.GetNatEnabled(),
		Subnet:         network.GetSubnet(),
		IpamMode:       ipamMode,
		DnsMode:        dnsMode,
		DnsNameservers: network.GetDnsNameservers(),
		NodeId:         nodeId,
		Status:         status,
		StatusError:    network.GetStatusError(),
	}

	switch details := network.GetDetails().(type) {
	case *repositories.VlanDetails:
		resp.Transport = &northbound.InspectNetworkResponse_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: details.VlanId},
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
		return nil, fmt.Errorf("unknown network details type for network %s", network.GetId())
	}

	return resp, nil
}
