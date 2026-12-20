package queries

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/models"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/services"
	"context"
	"fmt"
)

type ListPoolsQuery struct{}

type ListPoolsResult struct {
	Pools []*models.Pool
}

type ListPoolsHandler struct {
	dbFactory db.Factory
}

func NewListPoolsHandler(dbFactory db.Factory) *ListPoolsHandler {
	return &ListPoolsHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListPoolsHandler) Handle(ctx context.Context, _ ListPoolsQuery) (ListPoolsResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return ListPoolsResult{}, fmt.Errorf("creating db context: %w", err)
	}

	pools, err := dbContext.Pools().List(ctx, repositories.NewPoolFilter())
	if err != nil {
		return ListPoolsResult{}, fmt.Errorf("getting pools: %w", err)
	}

	return ListPoolsResult{Pools: pools}, nil
}

type InspectPoolQuery struct {
	Identifier string
}

type InspectPoolResult struct {
	Pool *models.Pool
}

type InspectPoolHandler struct {
	dbFactory        db.Factory
	identifierLookup services.IdentifierLookup
}

func NewInspectPoolHandler(dbFactory db.Factory, identifierLookup services.IdentifierLookup) *InspectPoolHandler {
	return &InspectPoolHandler{
		dbFactory:        dbFactory,
		identifierLookup: identifierLookup,
	}
}

func (h *InspectPoolHandler) Handle(ctx context.Context, query InspectPoolQuery) (InspectPoolResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return InspectPoolResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.PoolID(ctx, query.Identifier)
	if err != nil {
		return InspectPoolResult{}, fmt.Errorf("getting pool id: %w", err)
	}

	pool, err := dbContext.Pools().Find(ctx, id)
	if err != nil {
		return InspectPoolResult{}, fmt.Errorf("pool not found: %w", err)
	}

	return InspectPoolResult{Pool: pool}, nil
}
