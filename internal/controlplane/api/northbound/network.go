package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"

	"github.com/The127/ioc"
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

	vni, err := s.reserveVni(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("reserving vni: %w", err)
	}

	id, name, err := ParseIdAndName(req.Id, req.Name)
	if err != nil {
		return nil, fmt.Errorf("parsing id and name: %w", err)
	}

	network := repositories.NewNetwork(
		id,
		name,
		vni.GetVni(),
	)
	dbContext.Networks().Insert(network)

	vni.SetNetworkId(pointer.To(network.GetId()))
	dbContext.Vnis().Update(vni)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.CreateNetworkResponse{
		Id: network.GetId().String(),
	}, nil
}

func (s *NetworkServiceServer) reserveVni(ctx context.Context, scope *ioc.DependencyProvider) (*repositories.Vni, error) {
	innerScope := scope.NewScope()
	//goland:noinspection GoUnhandledErrorResult
	defer innerScope.Close()

	dbFactory := ioc.GetDependency[db.Factory](innerScope)
	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting inner transaction: %w", err)
	}

	vni, err := dbContext.Vnis().FindFree(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting free vni: %w", err)
	}

	if vni == nil {
		nextVni, err := dbContext.Vnis().GetNextVni(ctx)
		if err != nil {
			return nil, fmt.Errorf("getting next vni: %w", err)
		}

		vni = repositories.NewVni(nextVni)
		dbContext.Vnis().Insert(vni)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return vni, nil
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
		err = stream.Send(&northbound.ListNetworksResponse{
			Id:   network.GetId().String(),
			Name: network.GetName(),
		})
		if err != nil {
			return fmt.Errorf("sending network: %w", err)
		}
	}

	return nil
}
