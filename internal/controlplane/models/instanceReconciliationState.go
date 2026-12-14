package models

import (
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

var ErrInstanceReconciliationStateNotFound = errors.New("instance reconciliation state not found")
