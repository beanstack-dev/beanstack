package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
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

	network := repositories.NewNetwork(
		id,
		name,
		req.GetVni(),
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

func (s *NetworkServiceServer) DeleteNetwork(ctx context.Context, req *northbound.DeleteNetworkRequest) (*northbound.DeleteNetworkResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	id := uuid.MustParse(req.Id)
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
