package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

const localSegmentIDOffset = uint32(4095)

type NetworkTransport interface {
	networkTransport()
}

type VlanTransport struct {
	VlanID uint32
}

func (VlanTransport) networkTransport() {}

type LocalTransport struct{}

func (LocalTransport) networkTransport() {}

type VxlanVtepTransport struct{}

func (VxlanVtepTransport) networkTransport() {}

type VxlanEvpnTransport struct{}

func (VxlanEvpnTransport) networkTransport() {}

type CreateNetworkCommand struct {
	ID             uuid.UUID
	Name           string
	Transport      NetworkTransport
	NatEnabled     bool
	Subnet         string
	IpamMode       repositories.IpamMode
	DNSMode        repositories.DNSMode
	DNSNameservers []string
	Node           string
}

type CreateNetworkResult struct {
	ID uuid.UUID
}

func handleCreateNetwork(ctx context.Context, command CreateNetworkCommand) (CreateNetworkResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return CreateNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", command.ID))

	details, afterInsert, err := networkDetailsOf(ctx, scope, dbContext, command.ID, command.Transport)
	if err != nil {
		return CreateNetworkResult{}, err
	}

	nodeID, err := resolveNetworkNode(ctx, scope, dbContext, details, command.Node)
	if err != nil {
		return CreateNetworkResult{}, err
	}

	network := repositories.NewNetwork(
		command.ID,
		command.Name,
		details,
		command.NatEnabled,
		command.Subnet,
		command.IpamMode,
		command.DNSMode,
		command.DNSNameservers,
		nodeID,
	)
	dbContext.Networks().Insert(network)

	afterInsert()

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreateNetworkResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return CreateNetworkResult{ID: network.GetID()}, nil
}

func networkDetailsOf(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	networkID uuid.UUID,
	transport NetworkTransport,
) (repositories.NetworkDetails, func(), error) {
	switch transport := transport.(type) {
	case VlanTransport:
		return repositories.NewVlanDetails(transport.VlanID), func() {}, nil

	case LocalTransport:
		vni, err := reserveVni(ctx, scope)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving segment id: %w", err)
		}

		return repositories.NewLocalDetails(localSegmentIDOffset + vni.GetVni()), attachVni(dbContext, vni, networkID), nil

	case VxlanVtepTransport:
		vni, err := reserveVni(ctx, scope)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving vni: %w", err)
		}

		return repositories.NewVxlanVtepDetails(vni.GetVni()), attachVni(dbContext, vni, networkID), nil

	case VxlanEvpnTransport:
		vni, err := reserveVni(ctx, scope)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving vni: %w", err)
		}

		return repositories.NewVxlanEvpnDetails(vni.GetVni()), attachVni(dbContext, vni, networkID), nil

	default:
		return nil, nil, fmt.Errorf("unknown network transport: %T", transport)
	}
}

func attachVni(dbContext db.Context, vni *repositories.Vni, networkID uuid.UUID) func() {
	return func() {
		vni.SetNetworkID(pointer.To(networkID))
		dbContext.Vnis().Update(vni)
	}
}

func reserveVni(ctx context.Context, scope *ioc.DependencyProvider) (*repositories.Vni, error) {
	innerScope := scope.NewScope()
	defer logging.CloseAndLog(ctx, innerScope, "dependency scope")

	dbFactory := ioc.GetDependency[db.Factory](innerScope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	vni, err := dbContext.Vnis().FindFree(ctx)
	if err != nil {
		return nil, fmt.Errorf("finding free vni: %w", err)
	}

	if vni == nil {
		next, err := dbContext.Vnis().GetNextVni(ctx)
		if err != nil {
			return nil, fmt.Errorf("getting next vni: %w", err)
		}

		vni = repositories.NewVni(next)
		dbContext.Vnis().Insert(vni)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return vni, nil
}

func resolveNetworkNode(
	ctx context.Context,
	scope *ioc.DependencyProvider,
	dbContext db.Context,
	details repositories.NetworkDetails,
	nodeIdentifier string,
) (*uuid.UUID, error) {
	_, isLocalTransport := details.(*repositories.LocalDetails)

	if !isLocalTransport {
		if nodeIdentifier != "" {
			return nil, errors.New("a node is only valid for local transport networks")
		}

		return nil, nil
	}

	if nodeIdentifier != "" {
		identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

		nodeID, err := identifierCache.NodeID(ctx, nodeIdentifier)
		if err != nil {
			return nil, fmt.Errorf("getting node id: %w", err)
		}

		return pointer.To(nodeID), nil
	}

	nodes, err := dbContext.Nodes().List(ctx, repositories.NewNodeFilter())
	if err != nil {
		return nil, fmt.Errorf("listing nodes: %w", err)
	}

	switch len(nodes) {
	case 0:
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has no node to place a local network on"))

	case 1:
		return pointer.To(nodes[0].GetID()), nil

	default:
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the cluster has more than one node, a local network needs a node"))
	}
}

type ModifyNetworkCommand struct {
	Identifier string
	Name       *string
	DNS        *ModifyNetworkDNS
}

type ModifyNetworkDNS struct {
	Mode        repositories.DNSMode
	Nameservers []string
}

type ModifyNetworkResult struct{}

func handleModifyNetwork(ctx context.Context, command ModifyNetworkCommand) (ModifyNetworkResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ModifyNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, command.Identifier)
	if err != nil {
		return ModifyNetworkResult{}, fmt.Errorf("getting network id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return ModifyNetworkResult{}, fmt.Errorf("network not found: %w", err)
	}

	if command.Name != nil && *command.Name != network.GetName() {
		hasAdapters, err := dbContext.NetworkAdapters().Any(ctx, repositories.NewNetworkAdapterFilter().WithNetworkID(id))
		if err != nil {
			return ModifyNetworkResult{}, fmt.Errorf("listing network adapters: %w", err)
		}

		if hasAdapters {
			return ModifyNetworkResult{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("network %q has attached instances, renaming requires an empty network", network.GetName()))
		}

		network.SetName(*command.Name)
	}

	if command.DNS != nil {
		if network.GetIpamMode() == repositories.IpamModeUnmanaged && command.DNS.Mode != repositories.DNSModeDefault {
			return ModifyNetworkResult{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("dns_mode must be DNS_MODE_DEFAULT on an unmanaged network, beanstack owns no addressing there"))
		}

		if command.DNS.Mode == repositories.DNSModeCustom && network.GetSubnet() == "" {
			return ModifyNetworkResult{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("dns_mode DNS_MODE_CUSTOM needs a network with a subnet"))
		}

		dnsChanged := network.GetDNSMode() != command.DNS.Mode || !slices.Equal(network.GetDNSNameservers(), command.DNS.Nameservers)

		network.SetDNSMode(command.DNS.Mode)
		network.SetDNSNameservers(command.DNS.Nameservers)

		if dnsChanged {
			network.SetStatus(repositories.NetworkStatusPending)
			network.SetStatusError(nil)
		}
	}

	dbContext.Networks().Update(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return ModifyNetworkResult{}, fmt.Errorf("saving changes: %w", err)
	}

	if network.GetStatus() == repositories.NetworkStatusPending {
		r := ioc.GetDependency[reconciler.Reconciler](scope)
		r.ReconcileNetwork(ctx, network.GetID())
	}

	return ModifyNetworkResult{}, nil
}

type DeleteNetworkCommand struct {
	Identifier string
}

type DeleteNetworkResult struct{}

func handleDeleteNetwork(ctx context.Context, command DeleteNetworkCommand) (DeleteNetworkResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, command.Identifier)
	if err != nil {
		return DeleteNetworkResult{}, fmt.Errorf("getting network id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", id))

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return DeleteNetworkResult{}, fmt.Errorf("network not found: %w", err)
	}

	dbContext.Networks().Delete(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteNetworkResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return DeleteNetworkResult{}, nil
}

type ListNetworksCommand struct{}

type ListNetworksResult struct {
	Networks []*repositories.Network
}

func handleListNetworks(ctx context.Context, _ ListNetworksCommand) (ListNetworksResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return ListNetworksResult{}, fmt.Errorf("creating db context: %w", err)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter())
	if err != nil {
		return ListNetworksResult{}, fmt.Errorf("getting networks: %w", err)
	}

	return ListNetworksResult{Networks: networks}, nil
}

type InspectNetworkCommand struct {
	Identifier string
}

type InspectNetworkResult struct {
	Network *repositories.Network
}

func handleInspectNetwork(ctx context.Context, command InspectNetworkCommand) (InspectNetworkResult, error) {
	scope := interceptors.GetScope(ctx)
	dbFactory := ioc.GetDependency[db.Factory](scope)

	dbContext, err := dbFactory.NewContext(ctx)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	identifierCache := ioc.GetDependency[services.IdentifierLookup](scope)

	id, err := identifierCache.NetworkID(ctx, command.Identifier)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("getting network id: %w", err)
	}

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("network not found: %w", err)
	}

	return InspectNetworkResult{Network: network}, nil
}
