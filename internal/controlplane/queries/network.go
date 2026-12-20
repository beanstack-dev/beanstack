package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"context"
	"fmt"
)

type ListNetworksQuery struct{}

type ListNetworksResult struct {
	Networks []*models.Network
}

type ListNetworksHandler struct {
	dbFactory db.Factory
}

func NewListNetworksHandler(dbFactory db.Factory) *ListNetworksHandler {
	return &ListNetworksHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListNetworksHandler) Handle(ctx context.Context, _ ListNetworksQuery) (ListNetworksResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ListNetworksResult{}, fmt.Errorf("creating db context: %w", err)
	}

	networks, err := dbContext.Networks().List(ctx, repositories.NewNetworkFilter())
	if err != nil {
		return ListNetworksResult{}, fmt.Errorf("getting networks: %w", err)
	}

	return ListNetworksResult{Networks: networks}, nil
}

type InspectNetworkQuery struct {
	Identifier string
}

type InspectNetworkResult struct {
	Network *models.Network
}

type InspectNetworkHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewInspectNetworkHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *InspectNetworkHandler {
	return &InspectNetworkHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *InspectNetworkHandler) Handle(ctx context.Context, query InspectNetworkQuery) (InspectNetworkResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.NetworkID(ctx, query.Identifier)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("getting network id: %w", err)
	}

	network, err := dbContext.Networks().Find(ctx, id)
	if err != nil {
		return InspectNetworkResult{}, fmt.Errorf("network not found: %w", err)
	}

	return InspectNetworkResult{Network: network}, nil
}
