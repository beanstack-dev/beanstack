package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/api/types"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type VipServiceServer struct {
	northboundconnect.UnimplementedVipServiceHandler
}

func NewVipServiceServer() *VipServiceServer {
	return &VipServiceServer{}
}

func (s *VipServiceServer) CreateVip(ctx context.Context, req *connect.Request[northbound.CreateVipRequest]) (*connect.Response[northbound.CreateVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vip_name", req.Msg.GetName()))

	var network *repositories.Network

	if req.Msg.GetNetwork() != "" {
		identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

		networkID, err := identifierCache.NetworkID(ctx, req.Msg.GetNetwork())
		if err != nil {
			return nil, fmt.Errorf("getting network id: %w", err)
		}

		network, err = dbContext.Networks().Find(ctx, networkID)
		if err != nil {
			return nil, fmt.Errorf("network not found: %w", err)
		}

		if network.GetIpamMode() == repositories.IpamModeUnmanaged {
			return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("vips cannot be created on a network with IPAM_MODE_UNMANAGED"))
		}
	}

	vip, err := reserveVipAddress(ctx, scope, req.Msg.GetName(), network, req.Msg.GetAddress())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.CreateVipResponse{Id: vip.GetID().String(), Address: vip.GetAddress()}), nil
}

func (s *VipServiceServer) AttachVip(ctx context.Context, req *connect.Request[northbound.AttachVipRequest]) (*connect.Response[northbound.AttachVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.Msg.GetIdentifier())
	if err != nil {
		return nil, err
	}

	if vip.GetNetworkID() != nil && req.Msg.GetNetwork() != "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("network applies only to external vips, this vip is bound to its network"))
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.GetInstance())
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	taken, err := services.AttachVipToInstance(ctx, scope, dbContext, vip, instance, req.Msg.GetTake())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.AttachVipResponse{Taken: taken}), nil
}

func (s *VipServiceServer) DetachVip(ctx context.Context, req *connect.Request[northbound.DetachVipRequest]) (*connect.Response[northbound.DetachVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.Msg.GetIdentifier())
	if err != nil {
		return nil, err
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, req.Msg.GetInstance())
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	err = services.DetachVipFromInstance(ctx, scope, dbContext, vip, instance)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&northbound.DetachVipResponse{}), nil
}

func (s *VipServiceServer) DeleteVip(ctx context.Context, req *connect.Request[northbound.DeleteVipRequest]) (*connect.Response[northbound.DeleteVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.Msg.GetIdentifier())
	if err != nil {
		return nil, err
	}

	if vip.GetDesiredNetworkAdapterID() != nil || vip.GetNetworkAdapterID() != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("vip %q is attached, detach it first", *vip.GetName()))
	}

	dbContext.IPAddresses().Delete(vip)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return connect.NewResponse(&northbound.DeleteVipResponse{}), nil
}

func (s *VipServiceServer) findVip(ctx context.Context, scope *ioc.DependencyProvider, dbContext db.Context, identifier string) (*repositories.IPAddress, error) {
	vip, err := services.ResolveVip(ctx, scope, dbContext, identifier)
	if err != nil {
		return nil, err
	}

	return vip, nil
}

func vipStatusOf(vip *repositories.IPAddress) types.VipStatus {
	desired := vip.GetDesiredNetworkAdapterID()
	current := vip.GetNetworkAdapterID()

	if desired == nil && current == nil {
		return types.VipStatus_VIP_STATUS_READY
	}

	if desired != nil && current != nil && *desired == *current {
		return types.VipStatus_VIP_STATUS_READY
	}

	return types.VipStatus_VIP_STATUS_PENDING
}

func (s *VipServiceServer) holderInstanceID(ctx context.Context, dbContext db.Context, vip *repositories.IPAddress) (string, error) {
	if vip.GetDesiredNetworkAdapterID() == nil {
		return "", nil
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(*vip.GetDesiredNetworkAdapterID()))
	if err != nil {
		return "", fmt.Errorf("getting holder adapter: %w", err)
	}

	return adapter.GetInstanceID().String(), nil
}

func (s *VipServiceServer) InspectVip(ctx context.Context, req *connect.Request[northbound.InspectVipRequest]) (*connect.Response[northbound.InspectVipResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.Msg.GetIdentifier())
	if err != nil {
		return nil, err
	}

	status := vipStatusOf(vip)

	holder, err := s.holderInstanceID(ctx, dbContext, vip)
	if err != nil {
		return nil, err
	}

	networkID := ""
	if vip.GetNetworkID() != nil {
		networkID = vip.GetNetworkID().String()
	}

	name := ""
	if vip.GetName() != nil {
		name = *vip.GetName()
	}

	return connect.NewResponse(&northbound.InspectVipResponse{
		Id:               vip.GetID().String(),
		Name:             name,
		NetworkId:        networkID,
		Address:          vip.GetAddress(),
		Status:           status,
		StatusError:      vip.GetStatusError(),
		HolderInstanceId: holder,
	}), nil
}

func (s *VipServiceServer) ListVips(ctx context.Context, _ *connect.Request[northbound.ListVipsRequest], stream *connect.ServerStream[northbound.ListVipsResponse]) error {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vips, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithKind(repositories.IPAddressKindFloating))
	if err != nil {
		return fmt.Errorf("listing vips: %w", err)
	}

	for _, vip := range vips {
		status := vipStatusOf(vip)

		holder, err := s.holderInstanceID(ctx, dbContext, vip)
		if err != nil {
			return err
		}

		networkID := ""
		if vip.GetNetworkID() != nil {
			networkID = vip.GetNetworkID().String()
		}

		name := ""
		if vip.GetName() != nil {
			name = *vip.GetName()
		}

		err = stream.Send(&northbound.ListVipsResponse{
			Id:               vip.GetID().String(),
			Name:             name,
			NetworkId:        networkID,
			Address:          vip.GetAddress(),
			Status:           status,
			StatusError:      vip.GetStatusError(),
			HolderInstanceId: holder,
		})
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("sending vip: %w", err)
		}
	}

	return nil
}
