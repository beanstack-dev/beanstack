package queries

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type GetContainerQuery struct {
	ID uuid.UUID
}

type GetContainerResult struct {
	Container *repositories.Container
}

type GetContainerHandler struct {
	dbFactory db.Factory
}

func NewGetContainerHandler(dbFactory db.Factory) *GetContainerHandler {
	return &GetContainerHandler{
		dbFactory: dbFactory,
	}
}

func (h *GetContainerHandler) Handle(ctx context.Context, query GetContainerQuery) (GetContainerResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return GetContainerResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("container_id", query.ID))

	container, err := dbContext.Containers().Find(ctx, query.ID)
	if err != nil {
		return GetContainerResult{}, fmt.Errorf("getting container: %w", err)
	}

	return GetContainerResult{Container: container}, nil
}
