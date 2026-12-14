package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type Vip struct {
	IPAddress        *repositories.IPAddress
	HolderInstanceID *uuid.UUID
}

type CreateVipCommand struct {
	Name    string
	Network string
	Address string
}

type CreateVipResult struct {
	ID      uuid.UUID
	Address string
}

func handleCreateVip(ctx context.Context, command CreateVipCommand) (CreateVipResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return CreateVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vip_name", command.Name))

	var network *repositories.Network

	if command.Network != "" {
		identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

		networkID, err := identifierCache.NetworkID(ctx, command.Network)
		if err != nil {
			return CreateVipResult{}, fmt.Errorf("getting network id: %w", err)
		}

		network, err = dbContext.Networks().Find(ctx, networkID)
		if err != nil {
			return CreateVipResult{}, fmt.Errorf("network not found: %w", err)
		}

		if network.GetIpamMode() == repositories.IpamModeUnmanaged {
			return CreateVipResult{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("vips cannot be created on a network with IPAM_MODE_UNMANAGED"))
		}
	}

	vip, err := services.ReserveVipAddress(ctx, scope, command.Name, network, command.Address)
	if err != nil {
		return CreateVipResult{}, err
	}

	return CreateVipResult{ID: vip.GetID(), Address: vip.GetAddress()}, nil
}

type AttachVipCommand struct {
	Identifier string
	Network    string
	Instance   string
	Take       bool
}

type AttachVipResult struct {
	Taken bool
}

func handleAttachVip(ctx context.Context, command AttachVipCommand) (AttachVipResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return AttachVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := services.ResolveVip(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return AttachVipResult{}, err
	}

	if vip.GetNetworkID() != nil && command.Network != "" {
		return AttachVipResult{}, connect.NewError(connect.CodeInvalidArgument, errors.New("network applies only to external vips, this vip is bound to its network"))
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Instance)
	if err != nil {
		return AttachVipResult{}, err
	}

	taken, err := services.AttachVipToInstance(ctx, scope, dbContext, vip, instance, command.Take)
	if err != nil {
		return AttachVipResult{}, err
	}

	return AttachVipResult{Taken: taken}, nil
}

type DetachVipCommand struct {
	Identifier string
	Instance   string
}

type DetachVipResult struct{}

func handleDetachVip(ctx context.Context, command DetachVipCommand) (DetachVipResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DetachVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := services.ResolveVip(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return DetachVipResult{}, err
	}

	instance, err := findInstance(ctx, scope, dbContext, command.Instance)
	if err != nil {
		return DetachVipResult{}, err
	}

	err = services.DetachVipFromInstance(ctx, scope, dbContext, vip, instance)
	if err != nil {
		return DetachVipResult{}, err
	}

	return DetachVipResult{}, nil
}

func findInstance(ctx context.Context, scope *ioc.DependencyProvider, dbContext db.Context, identifier string) (*repositories.Instance, error) {
	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	instanceID, err := identifierCache.InstanceID(ctx, identifier)
	if err != nil {
		return nil, fmt.Errorf("getting instance id: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(instanceID))
	if err != nil {
		return nil, fmt.Errorf("instance not found: %w", err)
	}

	return instance, nil
}

type DeleteVipCommand struct {
	Identifier string
}

type DeleteVipResult struct{}

func handleDeleteVip(ctx context.Context, command DeleteVipCommand) (DeleteVipResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := services.ResolveVip(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return DeleteVipResult{}, err
	}

	if vip.GetDesiredNetworkAdapterID() != nil || vip.GetNetworkAdapterID() != nil {
		return DeleteVipResult{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("vip %q is attached, detach it first", *vip.GetName()))
	}

	dbContext.IPAddresses().Delete(vip)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteVipResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return DeleteVipResult{}, nil
}

type ListVipsCommand struct{}

type ListVipsResult struct {
	Vips []Vip
}

func handleListVips(ctx context.Context, _ ListVipsCommand) (ListVipsResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListVipsResult{}, fmt.Errorf("creating db context: %w", err)
	}

	addresses, err := dbContext.IPAddresses().List(ctx, repositories.NewIPAddressFilter().WithKind(repositories.IPAddressKindFloating))
	if err != nil {
		return ListVipsResult{}, fmt.Errorf("listing vips: %w", err)
	}

	vips := make([]Vip, 0, len(addresses))
	for _, address := range addresses {
		holder, err := holderInstanceIDOf(ctx, dbContext, address)
		if err != nil {
			return ListVipsResult{}, err
		}

		vips = append(vips, Vip{IPAddress: address, HolderInstanceID: holder})
	}

	return ListVipsResult{Vips: vips}, nil
}

type InspectVipCommand struct {
	Identifier string
}

type InspectVipResult struct {
	Vip Vip
}

func handleInspectVip(ctx context.Context, command InspectVipCommand) (InspectVipResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	address, err := services.ResolveVip(ctx, scope, dbContext, command.Identifier)
	if err != nil {
		return InspectVipResult{}, err
	}

	holder, err := holderInstanceIDOf(ctx, dbContext, address)
	if err != nil {
		return InspectVipResult{}, err
	}

	return InspectVipResult{Vip: Vip{IPAddress: address, HolderInstanceID: holder}}, nil
}

func holderInstanceIDOf(ctx context.Context, dbContext db.Context, vip *repositories.IPAddress) (*uuid.UUID, error) {
	if vip.GetDesiredNetworkAdapterID() == nil {
		return nil, nil
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(*vip.GetDesiredNetworkAdapterID()))
	if err != nil {
		return nil, fmt.Errorf("getting holder adapter: %w", err)
	}

	holder := adapter.GetInstanceID()

	return &holder, nil
}
