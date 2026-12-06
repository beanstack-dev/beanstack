package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type NetworkServiceServer struct {
	proto.UnimplementedNetworkServiceServer
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (s *NetworkServiceServer) UpdateAdapter(ctx context.Context, req *proto.UpdateAdapterRequest) (*proto.UpdateAdapterResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	adapterID, err := uuid.Parse(req.GetAdapterId())
	if err != nil {
		return nil, fmt.Errorf("parsing adapter id %q: %w", req.GetAdapterId(), err)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(adapterID))
	if err != nil {
		return nil, fmt.Errorf("getting network adapter %s from database: %w", adapterID, err)
	}

	if req.GetConfigVersion() < adapter.GetConfigVersion() {
		logging.FromContext(ctx).Infof("adapter %s already has config version %d, ignoring update at version %d", adapterID, adapter.GetConfigVersion(), req.GetConfigVersion())
		return &proto.UpdateAdapterResponse{}, nil
	}

	adapter.SetFixedAddresses(req.GetFixedAddresses())
	adapter.SetFloatingAddresses(req.GetFloatingAddresses())
	adapter.SetConfigVersion(req.GetConfigVersion())
	dbContext.NetworkAdapters().Update(adapter)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	r := ioc.GetDependency[reconciler.Reconciler](scope)

	err = r.EnsureAdapter(ctx, adapterID)
	if err != nil {
		return nil, fmt.Errorf("ensuring adapter %s: %w", adapterID, err)
	}

	return &proto.UpdateAdapterResponse{}, nil
}

func (s *NetworkServiceServer) UpdateNetwork(ctx context.Context, req *proto.UpdateNetworkRequest) (*proto.UpdateNetworkResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	networkID, err := uuid.Parse(req.GetNetworkId())
	if err != nil {
		return nil, fmt.Errorf("parsing network id %q: %w", req.GetNetworkId(), err)
	}

	network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithID(networkID))
	if err != nil {
		return nil, fmt.Errorf("getting network %s from database: %w", networkID, err)
	}

	if network == nil {
		logging.FromContext(ctx).Infof("network %s is not realized on this node, nothing to update", networkID)
		return &proto.UpdateNetworkResponse{}, nil
	}

	if req.GetConfigVersion() < network.GetConfigVersion() {
		logging.FromContext(ctx).Infof("network %s already has config version %d, ignoring update at version %d", networkID, network.GetConfigVersion(), req.GetConfigVersion())
		return &proto.UpdateNetworkResponse{}, nil
	}

	dnsMode, err := dnsModeFromWire(req.GetDnsMode())
	if err != nil {
		return nil, err
	}

	network.SetDNSMode(dnsMode)
	network.SetDNSNameservers(req.GetDnsNameservers())
	network.SetConfigVersion(req.GetConfigVersion())
	dbContext.Networks().Update(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &proto.UpdateNetworkResponse{}, nil
}
