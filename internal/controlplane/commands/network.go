package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"fmt"
	"slices"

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
	IpamMode       models.IpamMode
	DNSMode        models.DNSMode
	DNSNameservers []string
	Node           string
}

type CreateNetworkResult struct {
	ID uuid.UUID
}

type CreateNetworkHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewCreateNetworkHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *CreateNetworkHandler {
	return &CreateNetworkHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *CreateNetworkHandler) Handle(ctx context.Context, command CreateNetworkCommand) (CreateNetworkResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return CreateNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("network_id", command.ID))

	details, afterInsert, err := h.networkDetailsOf(ctx, dbContext, command.ID, command.Transport)
	if err != nil {
		return CreateNetworkResult{}, err
	}

	nodeID, err := h.resolveNetworkNode(ctx, dbContext, details, command.Node)
	if err != nil {
		return CreateNetworkResult{}, err
	}

	network := models.NewNetwork(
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

func (h *CreateNetworkHandler) networkDetailsOf(
	ctx context.Context,
	dbContext db.Context,
	networkID uuid.UUID,
	transport NetworkTransport,
) (models.NetworkDetails, func(), error) {
	switch transport := transport.(type) {
	case VlanTransport:
		return models.NewVlanDetails(transport.VlanID), func() {}, nil

	case LocalTransport:
		vni, err := h.reserveVni(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving segment id: %w", err)
		}

		return models.NewLocalDetails(localSegmentIDOffset + vni.GetVni()), attachVni(dbContext, vni, networkID), nil

	case VxlanVtepTransport:
		vni, err := h.reserveVni(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving vni: %w", err)
		}

		return models.NewVxlanVtepDetails(vni.GetVni()), attachVni(dbContext, vni, networkID), nil

	case VxlanEvpnTransport:
		vni, err := h.reserveVni(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("reserving vni: %w", err)
		}

		return models.NewVxlanEvpnDetails(vni.GetVni()), attachVni(dbContext, vni, networkID), nil

	default:
		return nil, nil, fmt.Errorf("unknown network transport: %T", transport)
	}
}

func attachVni(dbContext db.Context, vni *models.Vni, networkID uuid.UUID) func() {
	return func() {
		vni.SetNetworkID(pointer.To(networkID))
		dbContext.Vnis().Update(vni)
	}
}

func (h *CreateNetworkHandler) reserveVni(ctx context.Context) (*models.Vni, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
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

		vni = models.NewVni(next)
		dbContext.Vnis().Insert(vni)
	}

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("saving changes: %w", err)
	}

	return vni, nil
}

func (h *CreateNetworkHandler) resolveNetworkNode(
	ctx context.Context,
	dbContext db.Context,
	details models.NetworkDetails,
	nodeIdentifier string,
) (*uuid.UUID, error) {
	_, isLocalTransport := details.(*models.LocalDetails)

	if !isLocalTransport {
		if nodeIdentifier != "" {
			return nil, models.ErrNetworkNodeOnlyForLocalTransport
		}

		return nil, nil
	}

	if nodeIdentifier != "" {
		nodeID, err := h.identifierLookup.NodeID(ctx, nodeIdentifier)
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
		return nil, models.ErrNoNodeForLocalNetwork

	case 1:
		return pointer.To(nodes[0].GetID()), nil

	default:
		return nil, models.ErrLocalNetworkNeedsNode
	}
}

type ModifyNetworkCommand struct {
	Identifier string
	Name       *string
	DNS        *ModifyNetworkDNS
}

type ModifyNetworkDNS struct {
	Mode        models.DNSMode
	Nameservers []string
}

type ModifyNetworkResult struct{}

type ModifyNetworkHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewModifyNetworkHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *ModifyNetworkHandler {
	return &ModifyNetworkHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *ModifyNetworkHandler) Handle(ctx context.Context, command ModifyNetworkCommand) (ModifyNetworkResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ModifyNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.NetworkID(ctx, command.Identifier)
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
			return ModifyNetworkResult{}, fmt.Errorf("network %q: %w", network.GetName(), models.ErrNetworkHasInstances)
		}

		network.SetName(*command.Name)
	}

	if command.DNS != nil {
		if network.GetIpamMode() == models.IpamModeUnmanaged && command.DNS.Mode != models.DNSModeDefault {
			return ModifyNetworkResult{}, models.ErrDNSModeNotDefaultOnUnmanaged
		}

		if command.DNS.Mode == models.DNSModeCustom && network.GetSubnet() == "" {
			return ModifyNetworkResult{}, models.ErrCustomDNSNeedsSubnet
		}

		dnsChanged := network.GetDNSMode() != command.DNS.Mode || !slices.Equal(network.GetDNSNameservers(), command.DNS.Nameservers)

		network.SetDNSMode(command.DNS.Mode)
		network.SetDNSNameservers(command.DNS.Nameservers)

		if dnsChanged {
			network.SetStatus(models.NetworkStatusPending)
			network.SetStatusError(nil)
		}
	}

	dbContext.Networks().Update(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return ModifyNetworkResult{}, fmt.Errorf("saving changes: %w", err)
	}

	if network.GetStatus() == models.NetworkStatusPending {
		h.reconciler.ReconcileNetwork(ctx, network.GetID())
	}

	return ModifyNetworkResult{}, nil
}

type DeleteNetworkCommand struct {
	Identifier string
}

type DeleteNetworkResult struct{}

type DeleteNetworkHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewDeleteNetworkHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *DeleteNetworkHandler {
	return &DeleteNetworkHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *DeleteNetworkHandler) Handle(ctx context.Context, command DeleteNetworkCommand) (DeleteNetworkResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.NetworkID(ctx, command.Identifier)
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
