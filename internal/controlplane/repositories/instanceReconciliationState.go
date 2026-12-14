package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type InstanceReconciliationStateFilter struct {
	instanceID *uuid.UUID
}

func NewInstanceReconciliationStateFilter() *InstanceReconciliationStateFilter {
	return &InstanceReconciliationStateFilter{}
}

func (f *InstanceReconciliationStateFilter) clone() *InstanceReconciliationStateFilter {
	clone := *f
	return &clone
}

func (f *InstanceReconciliationStateFilter) WithInstanceID(instanceID uuid.UUID) *InstanceReconciliationStateFilter {
	result := f.clone()
	result.instanceID = &instanceID

	return result
}

func (f *InstanceReconciliationStateFilter) HasInstanceID() bool {
	return f.instanceID != nil
}

func (f *InstanceReconciliationStateFilter) GetInstanceID() uuid.UUID {
	return pointer.DerefOrZero(f.instanceID)
}

type InstanceReconciliationStateRepository interface {
	Any(ctx context.Context, filter *InstanceReconciliationStateFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *InstanceReconciliationStateFilter) (*models.InstanceReconciliationState, error)
	First(ctx context.Context, filter *InstanceReconciliationStateFilter) (*models.InstanceReconciliationState, error)
	ListMissedReconciliations(ctx context.Context) ([]*models.InstanceReconciliationState, error)
	Upsert(instanceReconciliationState *models.InstanceReconciliationState)
}
