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

type CreatePoolCommand struct {
	ID      uuid.UUID
	Name    string
	Details models.PoolDetails
}

type CreatePoolResult struct {
	ID uuid.UUID
}

type CreatePoolHandler struct {
	dbFactory  db.Factory
	reconciler reconciler.Reconciler
}

func NewCreatePoolHandler(dbFactory db.Factory, reconciler reconciler.Reconciler) *CreatePoolHandler {
	return &CreatePoolHandler{
		dbFactory:  dbFactory,
		reconciler: reconciler,
	}
}

func (h *CreatePoolHandler) Handle(ctx context.Context, command CreatePoolCommand) (CreatePoolResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return CreatePoolResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("pool_id", command.ID))

	pool := models.NewPool(command.ID, command.Name, command.Details)
	dbContext.Pools().Insert(pool)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return CreatePoolResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.ReconcilePool(ctx, pool.GetID())

	return CreatePoolResult{ID: pool.GetID()}, nil
}

type DeletePoolCommand struct {
	Identifier string
}

type DeletePoolResult struct{}

type DeletePoolHandler struct {
	dbFactory        db.Factory
	reconciler       reconciler.Reconciler
	identifierLookup services.IdentifierLookup
}

func NewDeletePoolHandler(dbFactory db.Factory, reconciler reconciler.Reconciler, identifierLookup services.IdentifierLookup) *DeletePoolHandler {
	return &DeletePoolHandler{
		dbFactory:        dbFactory,
		reconciler:       reconciler,
		identifierLookup: identifierLookup,
	}
}

func (h *DeletePoolHandler) Handle(ctx context.Context, command DeletePoolCommand) (DeletePoolResult, error) {
	dbContext, err := h.dbFactory.NewContext(ctx)
	if err != nil {
		return DeletePoolResult{}, fmt.Errorf("creating db context: %w", err)
	}

	id, err := h.identifierLookup.PoolID(ctx, command.Identifier)
	if err != nil {
		return DeletePoolResult{}, fmt.Errorf("getting pool id: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("pool_id", id))

	pool, err := dbContext.Pools().Find(ctx, id)
	if err != nil {
		return DeletePoolResult{}, fmt.Errorf("pool not found: %w", err)
	}

	hasVolumes, err := dbContext.Volumes().Any(ctx, repositories.NewVolumeFilter().WithPoolID(pool.GetID()))
	if err != nil {
		return DeletePoolResult{}, fmt.Errorf("checking for volumes: %w", err)
	}

	if hasVolumes {
		return DeletePoolResult{}, fmt.Errorf("pool %q: %w", pool.GetName(), models.ErrPoolHasVolumes)
	}

	pool.SetStatus(models.PoolStatusDeleting)
	dbContext.Pools().Update(pool)

	err = dbContext.SaveChanges(ctx)
	if err != nil {
		return DeletePoolResult{}, fmt.Errorf("saving changes: %w", err)
	}

	h.reconciler.ReconcilePool(ctx, pool.GetID())

	return DeletePoolResult{}, nil
}
