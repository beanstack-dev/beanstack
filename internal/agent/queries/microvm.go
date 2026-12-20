package queries

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"github.com/google/uuid"
)

type GetMicroVMQuery struct {
	ID uuid.UUID
}

type GetMicroVMResult struct {
	MicroVM *repositories.MicroVM
}

type GetMicroVMHandler struct {
	dbFactory db.Factory
}

func NewGetMicroVMHandler(dbFactory db.Factory) *GetMicroVMHandler {
	return &GetMicroVMHandler{
		dbFactory: dbFactory,
	}
}

func (h *GetMicroVMHandler) Handle(ctx context.Context, query GetMicroVMQuery) (GetMicroVMResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return GetMicroVMResult{}, fmt.Errorf("creating db context: %w", err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("microvm_id", query.ID))

	microVM, err := dbContext.MicroVms().Find(ctx, query.ID)
	if err != nil {
		return GetMicroVMResult{}, fmt.Errorf("getting microvm: %w", err)
	}

	return GetMicroVMResult{MicroVM: microVM}, nil
}
