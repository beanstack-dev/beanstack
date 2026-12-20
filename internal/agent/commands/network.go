package commands

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type UpdateNetworkCommand struct {
	NetworkID      uuid.UUID
	DNSMode        models.DNSMode
	DNSNameservers []string
	ConfigVersion  uint64
}

type UpdateNetworkResult struct{}

type UpdateNetworkHandler struct {
	dbFactory db.Factory
}

func NewUpdateNetworkHandler(dbFactory db.Factory) *UpdateNetworkHandler {
	return &UpdateNetworkHandler{
		dbFactory: dbFactory,
	}
}

func (h *UpdateNetworkHandler) Handle(ctx context.Context, command UpdateNetworkCommand) (UpdateNetworkResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return UpdateNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	network, err := dbContext.Networks().FirstOrNil(ctx, repositories.NewNetworkFilter().WithID(command.NetworkID))
	if err != nil {
		return UpdateNetworkResult{}, fmt.Errorf("getting network %s from database: %w", command.NetworkID, err)
	}

	if network == nil {
		logging.FromContext(ctx).Infof("network %s is not realized on this node, nothing to update", command.NetworkID)
		return UpdateNetworkResult{}, nil
	}

	if command.ConfigVersion < network.GetConfigVersion() {
		logging.FromContext(ctx).Infof("network %s already has config version %d, ignoring update at version %d", command.NetworkID, network.GetConfigVersion(), command.ConfigVersion)
		return UpdateNetworkResult{}, nil
	}

	network.SetDNSMode(command.DNSMode)
	network.SetDNSNameservers(command.DNSNameservers)
	network.SetConfigVersion(command.ConfigVersion)
	dbContext.Networks().Update(network)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return UpdateNetworkResult{}, fmt.Errorf("saving changes: %w", err)
	}

	return UpdateNetworkResult{}, nil
}

type UpdateAdapterCommand struct {
	AdapterID         uuid.UUID
	FixedAddresses    []string
	FloatingAddresses []string
	ConfigVersion     uint64
}

type UpdateAdapterResult struct{}

type UpdateAdapterHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewUpdateAdapterHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *UpdateAdapterHandler {
	return &UpdateAdapterHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *UpdateAdapterHandler) Handle(ctx context.Context, command UpdateAdapterCommand) (UpdateAdapterResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return UpdateAdapterResult{}, fmt.Errorf("creating db context: %w", err)
	}

	adapter, err := dbContext.NetworkAdapters().First(ctx, repositories.NewNetworkAdapterFilter().WithID(command.AdapterID))
	if err != nil {
		return UpdateAdapterResult{}, fmt.Errorf("getting network adapter %s from database: %w", command.AdapterID, err)
	}

	if command.ConfigVersion < adapter.GetConfigVersion() {
		logging.FromContext(ctx).Infof("adapter %s already has config version %d, ignoring update at version %d", command.AdapterID, adapter.GetConfigVersion(), command.ConfigVersion)
		return UpdateAdapterResult{}, nil
	}

	adapter.SetFixedAddresses(command.FixedAddresses)
	adapter.SetFloatingAddresses(command.FloatingAddresses)
	adapter.SetConfigVersion(command.ConfigVersion)
	dbContext.NetworkAdapters().Update(adapter)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return UpdateAdapterResult{}, fmt.Errorf("saving changes: %w", err)
	}

	err = h.reconciler.EnsureAdapter(ctx, command.AdapterID)
	if err != nil {
		return UpdateAdapterResult{}, fmt.Errorf("ensuring adapter %s: %w", command.AdapterID, err)
	}

	return UpdateAdapterResult{}, nil
}
