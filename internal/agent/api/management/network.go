package management

import (
	proto "beanstack/api/agent/management"
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type NetworkServiceServer struct {
	managementconnect.UnimplementedNetworkServiceHandler
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (s *NetworkServiceServer) UpdateAdapter(ctx context.Context, req *connect.Request[proto.UpdateAdapterRequest]) (*connect.Response[proto.UpdateAdapterResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	adapterID, err := uuid.Parse(req.Msg.GetAdapterId())
	if err != nil {
		return nil, fmt.Errorf("parsing adapter id %q: %w", req.Msg.GetAdapterId(), err)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(adapterID))
	if err != nil {
		return nil, fmt.Errorf("getting network adapter %s from database: %w", adapterID, err)
	}

	if req.Msg.GetConfigVersion() < adapter.GetConfigVersion() {
		logging.FromContext(ctx).Infof("adapter %s already has config version %d, ignoring update at version %d", adapterID, adapter.GetConfigVersion(), req.Msg.GetConfigVersion())
		return connect.NewResponse(&proto.UpdateAdapterResponse{}), nil
	}

	adapter.SetFixedAddresses(req.Msg.GetFixedAddresses())
	adapter.SetFloatingAddresses(req.Msg.GetFloatingAddresses())
	adapter.SetConfigVersion(req.Msg.GetConfigVersion())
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

	return connect.NewResponse(&proto.UpdateAdapterResponse{}), nil
}

func (s *NetworkServiceServer) UpdateNetwork(ctx context.Context, req *connect.Request[proto.UpdateNetworkRequest]) (*connect.Response[proto.UpdateNetworkResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	networkID, err := uuid.Parse(req.Msg.GetNetworkId())
	if err != nil {
		return nil, fmt.Errorf("parsing network id %q: %w", req.Msg.GetNetworkId(), err)
	}

	network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithID(networkID))
	if err != nil {
		return nil, fmt.Errorf("getting network %s from database: %w", networkID, err)
	}

	if network == nil {
		logging.FromContext(ctx).Infof("network %s is not realized on this node, nothing to update", networkID)
		return connect.NewResponse(&proto.UpdateNetworkResponse{}), nil
	}

	if req.Msg.GetConfigVersion() < network.GetConfigVersion() {
		logging.FromContext(ctx).Infof("network %s already has config version %d, ignoring update at version %d", networkID, network.GetConfigVersion(), req.Msg.GetConfigVersion())
		return connect.NewResponse(&proto.UpdateNetworkResponse{}), nil
	}

	dnsMode, err := dnsModeFromWire(req.Msg.GetDnsMode())
	if err != nil {
		return nil, err
	}

	network.SetDNSMode(dnsMode)
	network.SetDNSNameservers(req.Msg.GetDnsNameservers())
	network.SetConfigVersion(req.Msg.GetConfigVersion())
	dbContext.Networks().Update(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&proto.UpdateNetworkResponse{}), nil
}
