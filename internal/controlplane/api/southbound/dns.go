package southbound

import (
	"beanstack/api/controlplane/southbound"
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *InstanceServiceServer) ResolveInstanceName(ctx context.Context, req *connect.Request[southbound.ResolveInstanceNameRequest]) (*connect.Response[southbound.ResolveInstanceNameResponse], error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	requestingID, err := uuid.Parse(req.Msg.GetRequestingInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid id %q: %w", req.Msg.GetRequestingInstanceId(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", requestingID))

	requesterAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(requestingID))
	if err != nil {
		return nil, fmt.Errorf("getting adapters of requesting instance: %w", err)
	}

	requesterNetworks := make(map[uuid.UUID]bool, len(requesterAdapters))
	for _, adapter := range requesterAdapters {
		requesterNetworks[adapter.GetNetworkID()] = true
	}

	var restrictTo *uuid.UUID

	if req.Msg.GetNetworkName() != "" {
		network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithName(req.Msg.GetNetworkName()))
		if err != nil {
			return nil, fmt.Errorf("getting network %q: %w", req.Msg.GetNetworkName(), err)
		}

		if network == nil || !requesterNetworks[network.GetID()] {
			return nil, status.Error(codes.NotFound, "the requesting instance is not on a network with this name")
		}

		id := network.GetID()
		restrictTo = &id
	}

	target, err := dbContext.Instances().FirstOrNil(ctx, repositories.NewInstanceFilter().WithName(req.Msg.GetInstanceName()))
	if err != nil {
		return nil, fmt.Errorf("getting instance %q: %w", req.Msg.GetInstanceName(), err)
	}

	networkNames := make(map[uuid.UUID]string)

	response := &southbound.ResolveInstanceNameResponse{}
	matched := 0

	appendAdapter := func(adapter *repositories.NetworkAdapter) error {
		matched++

		name, ok := networkNames[adapter.GetNetworkID()]
		if !ok {
			network, err := dbContext.Networks().Find(ctx, adapter.GetNetworkID())
			if err != nil {
				return fmt.Errorf("getting network %s: %w", adapter.GetNetworkID(), err)
			}

			name = network.GetName()
			networkNames[adapter.GetNetworkID()] = name
		}

		addresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithNetworkAdapterID(adapter.GetID()))
		if err != nil {
			return fmt.Errorf("getting addresses of adapter %s: %w", adapter.GetID(), err)
		}

		for _, address := range addresses {
			response.Addresses = append(response.Addresses, &southbound.ResolvedInstanceAddress{
				Address:     address.GetAddress(),
				NetworkName: name,
			})
		}

		return nil
	}

	if target != nil {
		targetAdapters, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithInstanceID(target.GetID()))
		if err != nil {
			return nil, fmt.Errorf("getting adapters of instance %q: %w", req.Msg.GetInstanceName(), err)
		}

		for _, adapter := range targetAdapters {
			if !requesterNetworks[adapter.GetNetworkID()] {
				continue
			}

			if restrictTo != nil && *restrictTo != adapter.GetNetworkID() {
				continue
			}

			err = appendAdapter(adapter)
			if err != nil {
				return nil, err
			}
		}
	}

	searchNetworks := make([]uuid.UUID, 0, len(requesterNetworks))
	if restrictTo != nil {
		searchNetworks = append(searchNetworks, *restrictTo)
	} else {
		for networkID := range requesterNetworks {
			searchNetworks = append(searchNetworks, networkID)
		}
	}

	if len(searchNetworks) > 0 {
		candidates, err := dbContext.NetworkAdapters().List(ctx, repositories.NewNetworkAdapterFilter().WithNetworkIDs(searchNetworks))
		if err != nil {
			return nil, fmt.Errorf("getting adapters on the requester's networks: %w", err)
		}

		for _, adapter := range candidates {
			if !slices.Contains(adapter.GetAliases(), req.Msg.GetInstanceName()) {
				continue
			}

			if target != nil && adapter.GetInstanceID() == target.GetID() {
				continue
			}

			err = appendAdapter(adapter)
			if err != nil {
				return nil, err
			}
		}
	}

	if matched == 0 {
		return nil, status.Error(codes.NotFound, "no instance with this name")
	}

	return connect.NewResponse(response), nil
}
