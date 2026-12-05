package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type InstanceReconciliationState struct {
	instanceId            uuid.UUID
	lastReconciledVersion any
}

func NewInstanceReconciliationState(instanceId uuid.UUID, lastReconciledVersion any) *InstanceReconciliationState {
	return &InstanceReconciliationState{
		instanceId:            instanceId,
		lastReconciledVersion: lastReconciledVersion,
	}
}

func NewInstanceReconciliationStateFromDB(instanceId uuid.UUID, lastReconciledVersion any) *InstanceReconciliationState {
	return &InstanceReconciliationState{
		instanceId:            instanceId,
		lastReconciledVersion: lastReconciledVersion,
	}
}

func (i *InstanceReconciliationState) GetInstanceId() uuid.UUID {
	return i.instanceId
}

func (i *InstanceReconciliationState) GetLastReconciledVersion() any {
	return i.lastReconciledVersion
}

func (i *InstanceReconciliationState) SetLastReconciledVersion(lastReconciledVersion any) {
	i.lastReconciledVersion = lastReconciledVersion
}

type InstanceReconciliationStateFilter struct {
	instanceId *uuid.UUID
}

func NewInstanceReconciliationStateFilter() *InstanceReconciliationStateFilter {
	return &InstanceReconciliationStateFilter{}
}

func (f *InstanceReconciliationStateFilter) clone() *InstanceReconciliationStateFilter {
	clone := *f
	return &clone
}

func (f *InstanceReconciliationStateFilter) WithInstanceId(instanceId uuid.UUID) *InstanceReconciliationStateFilter {
	result := f.clone()
	result.instanceId = &instanceId

	return result
}

func (f *InstanceReconciliationStateFilter) HasInstanceId() bool {
	return f.instanceId != nil
}

func (f *InstanceReconciliationStateFilter) GetInstanceId() uuid.UUID {
	return pointer.DerefOrZero(f.instanceId)
}

var ErrInstanceReconciliationStateNotFound = errors.New("instance reconciliation state not found")

type InstanceReconciliationStateRepository interface {
	Any(ctx context.Context, filter *InstanceReconciliationStateFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *InstanceReconciliationStateFilter) (*InstanceReconciliationState, error)
	First(ctx context.Context, filter *InstanceReconciliationStateFilter) (*InstanceReconciliationState, error)
	ListMissedReconciliations(ctx context.Context) ([]*InstanceReconciliationState, error)
	Upsert(instanceReconciliationState *InstanceReconciliationState)
}
