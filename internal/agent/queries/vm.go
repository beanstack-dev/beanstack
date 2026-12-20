package queries

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type GetVMQuery struct {
	ID uuid.UUID
}

type GetVMResult struct {
	VM *repositories.VM
}

type GetVMHandler struct {
	dbFactory db.Factory
}

func NewGetVMHandler(dbFactory db.Factory) *GetVMHandler {
	return &GetVMHandler{
		dbFactory: dbFactory,
	}
}

func (h *GetVMHandler) Handle(ctx context.Context, query GetVMQuery) (GetVMResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return GetVMResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vm_id", query.ID))

	vm, err := dbContext.Vms().Find(ctx, query.ID)
	if err != nil {
		return GetVMResult{}, fmt.Errorf("getting vm: %w", err)
	}

	return GetVMResult{VM: vm}, nil
}
