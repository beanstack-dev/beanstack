package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type InstanceReconciliationState struct {
	instanceID            uuid.UUID
	lastReconciledVersion any
}

func NewInstanceReconciliationState(instanceID uuid.UUID, lastReconciledVersion any) *InstanceReconciliationState {
	return &InstanceReconciliationState{
		instanceID:            instanceID,
		lastReconciledVersion: lastReconciledVersion,
	}
}

func NewInstanceReconciliationStateFromDB(instanceID uuid.UUID, lastReconciledVersion any) *InstanceReconciliationState {
	return &InstanceReconciliationState{
		instanceID:            instanceID,
		lastReconciledVersion: lastReconciledVersion,
	}
}

func (i *InstanceReconciliationState) GetInstanceID() uuid.UUID {
	return i.instanceID
}

func (i *InstanceReconciliationState) GetLastReconciledVersion() any {
	return i.lastReconciledVersion
}

func (i *InstanceReconciliationState) SetLastReconciledVersion(lastReconciledVersion any) {
	i.lastReconciledVersion = lastReconciledVersion
}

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

var ErrInstanceReconciliationStateNotFound = errors.New("instance reconciliation state not found")

type InstanceReconciliationStateRepository interface {
	Any(ctx context.Context, filter *InstanceReconciliationStateFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *InstanceReconciliationStateFilter) (*InstanceReconciliationState, error)
	First(ctx context.Context, filter *InstanceReconciliationStateFilter) (*InstanceReconciliationState, error)
	ListMissedReconciliations(ctx context.Context) ([]*InstanceReconciliationState, error)
	Upsert(instanceReconciliationState *InstanceReconciliationState)
}
