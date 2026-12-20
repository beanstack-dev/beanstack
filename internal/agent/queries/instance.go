package queries

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
	"beanstack/internal/agent/repositories"
	"context"
	"fmt"
)

type ListInstanceStatesQuery struct{}

type ListInstanceStatesResult struct {
	VMs        []*models.VM
	MicroVMs   []*models.MicroVM
	Containers []*models.Container
}

type ListInstanceStatesHandler struct {
	dbFactory db.Factory
}

func NewListInstanceStatesHandler(dbFactory db.Factory) *ListInstanceStatesHandler {
	return &ListInstanceStatesHandler{
		dbFactory: dbFactory,
	}
}

func (h *ListInstanceStatesHandler) Handle(ctx context.Context, _ ListInstanceStatesQuery) (ListInstanceStatesResult, error) {
	dbContext, err := h.dbFactory.NewDbContext(ctx)
	if err != nil {
		return ListInstanceStatesResult{}, fmt.Errorf("creating db context: %w", err)
	}

	vms, err := dbContext.Vms().List(ctx, repositories.NewVMFilter())
	if err != nil {
		return ListInstanceStatesResult{}, fmt.Errorf("listing vms: %w", err)
	}

	microVMs, err := dbContext.MicroVms().List(ctx, repositories.NewMicroVMFilter())
	if err != nil {
		return ListInstanceStatesResult{}, fmt.Errorf("listing microvms: %w", err)
	}

	containers, err := dbContext.Containers().List(ctx, repositories.NewContainerFilter())
	if err != nil {
		return ListInstanceStatesResult{}, fmt.Errorf("listing containers: %w", err)
	}

	return ListInstanceStatesResult{
		VMs:        vms,
		MicroVMs:   microVMs,
		Containers: containers,
	}, nil
}
