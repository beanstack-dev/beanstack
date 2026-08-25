package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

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

	details, err := s.buildNetworkDetails(ctx, dbContext, id, req)
	if err != nil {
		return nil, err
	}

	network := repositories.NewNetwork(
		id,
		name,
		details,
		req.GetNatEnabled(),
		req.GetSubnet(),
	)
	dbContext.Networks().Insert(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.CreateNetworkResponse{
		Id: network.GetId().String(),
	}, nil
}

func (s *NetworkServiceServer) buildNetworkDetails(
	ctx context.Context,
	dbContext db.Context,
	networkId uuid.UUID,
	req *northbound.CreateNetworkRequest,
) (repositories.NetworkDetails, error) {
	switch transport := req.GetTransport().(type) {
	case *northbound.CreateNetworkRequest_Vlan:
		return repositories.NewVlanDetails(transport.Vlan.GetVlanId()), nil

	case *northbound.CreateNetworkRequest_Vxlan:
		vni, err := s.allocateVni(ctx, dbContext, networkId)
		if err != nil {
			return nil, fmt.Errorf("allocating vni: %w", err)
		}

		switch transport.Vxlan.GetFdb().(type) {
		case *northbound.VxlanTransport_Vtep:
			return repositories.NewVxlanVtepDetails(vni), nil

		case *northbound.VxlanTransport_Evpn:
			return repositories.NewVxlanEvpnDetails(vni), nil

		default:
			return nil, errors.New("vxlan transport requires an fdb mode (vtep or evpn) to be set")
		}

	default:
		return nil, errors.New("transport must be specified")
	}
}

func (s *NetworkServiceServer) allocateVni(ctx context.Context, dbContext db.Context, networkId uuid.UUID) (uint32, error) {
	free, err := dbContext.Vnis().FindFree(ctx)
	if err != nil {
		return 0, fmt.Errorf("finding free vni: %w", err)
	}

	if free != nil {
		free.SetNetworkId(&networkId)
		dbContext.Vnis().Update(free)
		return free.GetVni(), nil
	}

	next, err := dbContext.Vnis().GetNextVni(ctx)
	if err != nil {
		return 0, fmt.Errorf("getting next vni: %w", err)
	}

	allocated := repositories.NewVni(next)
	allocated.SetNetworkId(&networkId)
	dbContext.Vnis().Insert(allocated)

	return next, nil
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
		resp := &northbound.ListNetworksResponse{
			Id:         network.GetId().String(),
			Name:       network.GetName(),
			NatEnabled: network.GetNatEnabled(),
			Subnet:     network.GetSubnet(),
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
