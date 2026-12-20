package commands

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/reconciler"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type CreateVipCommand struct {
	Name    string
	Network string
	Address string
}

type CreateVipResult struct {
	ID      uuid.UUID
	Address string
}

type CreateVipHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewCreateVipHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *CreateVipHandler {
	return &CreateVipHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *CreateVipHandler) Handle(ctx context.Context, command CreateVipCommand) (CreateVipResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return CreateVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vip_name", command.Name))

	var network *models.Network

	if command.Network != "" {
		networkID, err := h.identifierLookup.NetworkID(ctx, command.Network)
		if err != nil {
			return CreateVipResult{}, fmt.Errorf("getting network id: %w", err)
		}

		network, err = dbContext.Networks().Find(ctx, networkID)
		if err != nil {
			return CreateVipResult{}, fmt.Errorf("network not found: %w", err)
		}

		if network.GetIpamMode() == models.IpamModeUnmanaged {
			return CreateVipResult{}, models.ErrVipOnUnmanagedNetwork
		}
	}

	vip, err := services.ReserveVipAddress(ctx, h.dbFactory, command.Name, network, command.Address)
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

type AttachVipHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewAttachVipHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *AttachVipHandler {
	return &AttachVipHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *AttachVipHandler) Handle(ctx context.Context, command AttachVipCommand) (AttachVipResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return AttachVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := services.ResolveVip(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return AttachVipResult{}, err
	}

	if vip.GetNetworkID() != nil && command.Network != "" {
		return AttachVipResult{}, models.ErrNetworkOnlyForExternalVips
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Instance)
	if err != nil {
		return AttachVipResult{}, err
	}

	taken, err := services.AttachVipToInstance(ctx, h.reconciler, dbContext, vip, instance, command.Take)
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

type DetachVipHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewDetachVipHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *DetachVipHandler {
	return &DetachVipHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *DetachVipHandler) Handle(ctx context.Context, command DetachVipCommand) (DetachVipResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DetachVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := services.ResolveVip(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return DetachVipResult{}, err
	}

	instance, err := services.ResolveInstance(ctx, h.identifierLookup, dbContext, command.Instance)
	if err != nil {
		return DetachVipResult{}, err
	}

	err = services.DetachVipFromInstance(ctx, h.reconciler, dbContext, vip, instance)
	if err != nil {
		return DetachVipResult{}, err
	}

	return DetachVipResult{}, nil
}

type DeleteVipCommand struct {
	Identifier string
}

type DeleteVipResult struct{}

type DeleteVipHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewDeleteVipHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *DeleteVipHandler {
	return &DeleteVipHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *DeleteVipHandler) Handle(ctx context.Context, command DeleteVipCommand) (DeleteVipResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DeleteVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vip, err := services.ResolveVip(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return DeleteVipResult{}, err
	}

	if vip.GetDesiredNetworkAdapterID() != nil || vip.GetNetworkAdapterID() != nil {
		return DeleteVipResult{}, fmt.Errorf("vip %q: %w", *vip.GetName(), models.ErrVipAttached)
	}

	dbContext.IPAddresses().Delete(vip)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeleteVipResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return DeleteVipResult{}, nil
}

type ClaimVipCommand struct {
	RequestingInstanceID uuid.UUID
	Identifier           string
}

type ClaimVipResult struct {
	Taken   bool
	Address string
}

type ClaimVipHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewClaimVipHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *ClaimVipHandler {
	return &ClaimVipHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *ClaimVipHandler) Handle(ctx context.Context, command ClaimVipCommand) (ClaimVipResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ClaimVipResult{}, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithID(command.RequestingInstanceID))
	if err != nil {
		return ClaimVipResult{}, fmt.Errorf("getting requesting instance: %w", err)
	}

	vip, err := services.ResolveVip(ctx, h.identifierLookup, dbContext, command.Identifier)
	if err != nil {
		return ClaimVipResult{}, err
	}

	taken, err := services.AttachVipToInstance(ctx, h.reconciler, dbContext, vip, instance, true)
	if err != nil {
		return ClaimVipResult{}, err
	}

	logging.FromContext(ctx).Infof("instance %s claimed vip %s (taken: %t)", instance.GetName(), *vip.GetName(), taken)

	return ClaimVipResult{Taken: taken, Address: vip.GetAddress()}, nil
}
