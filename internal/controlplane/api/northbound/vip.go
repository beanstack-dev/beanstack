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
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/The127/ioc"
)

type VipServiceServer struct {
	northbound.UnimplementedVipServiceServer
}

func NewVipServiceServer() *VipServiceServer {
	return &VipServiceServer{}
}

func (s *VipServiceServer) CreateVip(ctx context.Context, req *northbound.CreateVipRequest) (*northbound.CreateVipResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vip_name", req.GetName()))

	var network *repositories.Network
	if req.GetNetwork() != "" {
		identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
		networkId, err := identifierCache.NetworkId(ctx, req.GetNetwork())
		if err != nil {
			return nil, fmt.Errorf("getting network id: %w", err)
		}

		network, err = dbContext.Networks().Find(ctx, networkId)
		if err != nil {
			return nil, fmt.Errorf("network not found: %w", err)
		}

		if network.GetIpamMode() == repositories.IpamModeUnmanaged {
			return nil, fmt.Errorf("network %q uses unmanaged ipam, vips cannot be created on it", network.GetName())
		}
	}

	vip, err := reserveVipAddress(ctx, scope, req.GetName(), network, req.GetAddress())
	if err != nil {
		return nil, err
	}

	return &northbound.CreateVipResponse{Id: vip.GetId().String(), Address: vip.GetAddress()}, nil
}

func (s *VipServiceServer) AttachVip(ctx context.Context, req *northbound.AttachVipRequest) (*northbound.AttachVipResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.GetIdentifier())
	if err != nil {
		return nil, err
	}

	if vip.GetNetworkId() == nil {
		return nil, fmt.Errorf("vip %q is external, attaching external vips is not supported yet", *vip.GetName())
	}

	if req.GetNetwork() != "" {
		return nil, fmt.Errorf("network is only for external vips, vip %q is bound to its network", *vip.GetName())
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	instanceId, err := identifierCache.InstanceId(ctx, req.GetInstance())
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(instanceId))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	if instance.GetKind() == repositories.InstanceKindContainer {
		return nil, fmt.Errorf("vips cannot be attached to containers yet, a container cannot configure the address itself and beanstack does not apply it live")
	}

	if instance.GetReservationStatus() != repositories.ReservationStatusPlaced {
		return nil, fmt.Errorf("instance %q is not placed yet, wait for its creation to finish", req.GetInstance())
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithInstanceId(instanceId).WithNetworkId(*vip.GetNetworkId()))
	if err != nil {
		return nil, fmt.Errorf("instance %q has no adapter on the vip's network: %w", req.GetInstance(), err)
	}

	targetId := adapter.GetId()
	oldDesired := vip.GetDesiredNetworkAdapterId()

	taken := oldDesired != nil && *oldDesired != targetId
	if taken && !req.GetTake() {
		return nil, fmt.Errorf("vip %q is attached to another instance, use take to move it", *vip.GetName())
	}

	if oldDesired == nil || *oldDesired != targetId {
		vip.SetDesiredNetworkAdapterId(&targetId)
		vip.SetStatus(repositories.IpAddressStatusPending)
		dbContext.IpAddresses().Update(vip)

		bumpAdapterConfigVersion(dbContext, adapter)

		if oldDesired != nil {
			oldAdapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithId(*oldDesired))
			if err != nil {
				return nil, fmt.Errorf("getting displaced holder adapter: %w", err)
			}

			bumpAdapterConfigVersion(dbContext, oldAdapter)
		}

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return nil, fmt.Errorf("saving changes: %w", err)
		}
	}

	rec := ioc.GetDependency[reconciler.Reconciler](scope)
	err = rec.ConvergeVip(ctx, vip.GetId())
	if err != nil {
		return nil, fmt.Errorf("vip %q attach is recorded but not yet realized, retry attach to converge: %w", *vip.GetName(), err)
	}

	return &northbound.AttachVipResponse{Taken: taken}, nil
}

func bumpAdapterConfigVersion(dbContext db.Context, adapter *repositories.NetworkAdapter) {
	adapter.SetConfigVersion(adapter.GetConfigVersion() + 1)
	dbContext.NetworkAdapters().Update(adapter)
}

func (s *VipServiceServer) DetachVip(ctx context.Context, req *northbound.DetachVipRequest) (*northbound.DetachVipResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.GetIdentifier())
	if err != nil {
		return nil, err
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	instanceId, err := identifierCache.InstanceId(ctx, req.GetInstance())
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	desired := vip.GetDesiredNetworkAdapterId()

	holderId := desired
	if holderId == nil {
		holderId = vip.GetNetworkAdapterId()
	}
	if holderId == nil {
		return &northbound.DetachVipResponse{}, nil
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithId(*holderId))
	if err != nil {
		return nil, fmt.Errorf("getting holder adapter: %w", err)
	}

	if adapter.GetInstanceId() != instanceId {
		return &northbound.DetachVipResponse{}, nil
	}

	if desired != nil {
		vip.SetDesiredNetworkAdapterId(nil)
		vip.SetStatus(repositories.IpAddressStatusPending)
		dbContext.IpAddresses().Update(vip)

		bumpAdapterConfigVersion(dbContext, adapter)

		err = dbContext.SaveChanges(ctx)
		if err != nil {
			return nil, fmt.Errorf("saving changes: %w", err)
		}
	}

	rec := ioc.GetDependency[reconciler.Reconciler](scope)
	err = rec.ConvergeVip(ctx, vip.GetId())
	if err != nil {
		return nil, fmt.Errorf("vip %q detach is recorded but not yet realized, retry detach to converge: %w", *vip.GetName(), err)
	}

	return &northbound.DetachVipResponse{}, nil
}

func (s *VipServiceServer) DeleteVip(ctx context.Context, req *northbound.DeleteVipRequest) (*northbound.DeleteVipResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.GetIdentifier())
	if err != nil {
		return nil, err
	}

	if vip.GetDesiredNetworkAdapterId() != nil || vip.GetNetworkAdapterId() != nil {
		return nil, fmt.Errorf("vip %q is attached, detach it first", *vip.GetName())
	}

	dbContext.IpAddresses().Delete(vip)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return &northbound.DeleteVipResponse{}, nil
}

func (s *VipServiceServer) findVip(ctx context.Context, scope *ioc.DependencyProvider, dbContext db.Context, identifier string) (*repositories.IpAddress, error) {
	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)
	id, err := identifierCache.VipId(ctx, identifier)
	if err != nil {
		return nil, fmt.Errorf("getting vip id: %w", err)
	}

	vip, err := dbContext.IpAddresses().Find(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("vip not found: %w", err)
	}

	if vip.GetKind() != repositories.IpAddressKindFloating {
		return nil, fmt.Errorf("vip not found: %w", repositories.ErrIpAddressNotFound)
	}

	return vip, nil
}

func vipStatusProtoOf(status repositories.IpAddressStatus) (types.VipStatus, error) {
	switch status {
	case repositories.IpAddressStatusReady:
		return types.VipStatus_VipStatusReady, nil

	case repositories.IpAddressStatusPending:
		return types.VipStatus_VipStatusPending, nil

	default:
		return 0, fmt.Errorf("unknown vip status: %s", status)
	}
}

func (s *VipServiceServer) holderInstanceId(ctx context.Context, dbContext db.Context, vip *repositories.IpAddress) (string, error) {
	if vip.GetDesiredNetworkAdapterId() == nil {
		return "", nil
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithId(*vip.GetDesiredNetworkAdapterId()))
	if err != nil {
		return "", fmt.Errorf("getting holder adapter: %w", err)
	}

	return adapter.GetInstanceId().String(), nil
}

func (s *VipServiceServer) InspectVip(ctx context.Context, req *northbound.InspectVipRequest) (*northbound.InspectVipResponse, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := s.findVip(ctx, scope, dbContext, req.GetIdentifier())
	if err != nil {
		return nil, err
	}

	status, err := vipStatusProtoOf(vip.GetStatus())
	if err != nil {
		return nil, err
	}

	holder, err := s.holderInstanceId(ctx, dbContext, vip)
	if err != nil {
		return nil, err
	}

	networkId := ""
	if vip.GetNetworkId() != nil {
		networkId = vip.GetNetworkId().String()
	}

	name := ""
	if vip.GetName() != nil {
		name = *vip.GetName()
	}

	return &northbound.InspectVipResponse{
		Id:               vip.GetId().String(),
		Name:             name,
		NetworkId:        networkId,
		Address:          vip.GetAddress(),
		Status:           status,
		StatusError:      vip.GetStatusError(),
		HolderInstanceId: holder,
	}, nil
}

func (s *VipServiceServer) ListVips(_ *northbound.ListVipsRequest, stream northbound.VipService_ListVipsServer) error {
	ctx := stream.Context()
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	vips, err := dbContext.IpAddresses().List(ctx, repositories.NewIpAddressFilter().WithKind(repositories.IpAddressKindFloating))
	if err != nil {
		return fmt.Errorf("listing vips: %w", err)
	}

	for _, vip := range vips {
		status, err := vipStatusProtoOf(vip.GetStatus())
		if err != nil {
			return err
		}

		holder, err := s.holderInstanceId(ctx, dbContext, vip)
		if err != nil {
			return err
		}

		networkId := ""
		if vip.GetNetworkId() != nil {
			networkId = vip.GetNetworkId().String()
		}

		name := ""
		if vip.GetName() != nil {
			name = *vip.GetName()
		}

		err = stream.Send(&northbound.ListVipsResponse{
			Id:               vip.GetId().String(),
			Name:             name,
			NetworkId:        networkId,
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
