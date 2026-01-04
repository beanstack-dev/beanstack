package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/lock"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type NetworkServiceServer struct {
	northbound.UnimplementedNetworkServiceServer
	networkLocks *lock.Manager
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{
		networkLocks: lock.NewManager(),
	}
}

func (s *NetworkServiceServer) CreateNetwork(ctx context.Context, req *northbound.CreateNetworkRequest) (*northbound.CreateNetworkResponse, error) {
	networkId := uuid.MustParse(req.NetworkId)
	err := s.networkLocks.TryLock(networkId)
	if err != nil {
		return nil, fmt.Errorf("locking network: %w", err)
	}
	defer s.networkLocks.Unlock(networkId)

	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting transaction: %w", err)
	}

	vni, err := s.reserveVni(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("reserving vni: %w", err)
	}

	network := repositories.NewNetwork(
		networkId,
		vni.GetVni(),
	)
	dbContext.Networks().Insert(network)

	vni.SetNetworkId(pointer.To(network.GetId()))
	dbContext.Vnis().Update(vni)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.CreateNetworkResponse{}, nil
}

func (s *NetworkServiceServer) reserveVni(ctx context.Context, scope *ioc.DependencyProvider) (*repositories.Vni, error) {
	innerScope := scope.NewScope()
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
