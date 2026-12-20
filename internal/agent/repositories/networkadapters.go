package repositories

import (
	"beanstack/internal/agent/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type NetworkAdapterFilter struct {
	id          *uuid.UUID
	vmID        *uuid.UUID
	microVMID   *uuid.UUID
	containerID *uuid.UUID
	networkID   *uuid.UUID
	adapterKey  *string
}

func NewNetworkAdapterFilter() *NetworkAdapterFilter {
	return &NetworkAdapterFilter{}
}

func (f *NetworkAdapterFilter) clone() *NetworkAdapterFilter {
	clone := *f
	return &clone
}

func (f *NetworkAdapterFilter) WithID(id uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *NetworkAdapterFilter) HasID() bool {
	return f.id != nil
}

func (f *NetworkAdapterFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *NetworkAdapterFilter) WithVMID(vmID uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.vmID = &vmID

	return result
}

func (f *NetworkAdapterFilter) HasVMID() bool {
	return f.vmID != nil
}

func (f *NetworkAdapterFilter) GetVMID() uuid.UUID {
	return pointer.DerefOrZero(f.vmID)
}

func (f *NetworkAdapterFilter) WithMicroVMID(microVMID uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.microVMID = &microVMID

	return result
}

func (f *NetworkAdapterFilter) HasMicroVMID() bool {
	return f.microVMID != nil
}

func (f *NetworkAdapterFilter) GetMicroVMID() uuid.UUID {
	return pointer.DerefOrZero(f.microVMID)
}

func (f *NetworkAdapterFilter) WithContainerID(containerID uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.containerID = &containerID

	return result
}

func (f *NetworkAdapterFilter) HasContainerID() bool {
	return f.containerID != nil
}

func (f *NetworkAdapterFilter) GetContainerID() uuid.UUID {
	return pointer.DerefOrZero(f.containerID)
}

func (f *NetworkAdapterFilter) WithNetworkID(networkID uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.networkID = &networkID

	return result
}

func (f *NetworkAdapterFilter) HasNetworkID() bool {
	return f.networkID != nil
}

func (f *NetworkAdapterFilter) GetNetworkID() uuid.UUID {
	return pointer.DerefOrZero(f.networkID)
}

func (f *NetworkAdapterFilter) WithAdapterKey(adapterKey string) *NetworkAdapterFilter {
	result := f.clone()
	result.adapterKey = &adapterKey

	return result
}

func (f *NetworkAdapterFilter) HasAdapterKey() bool {
	return f.adapterKey != nil
}

func (f *NetworkAdapterFilter) GetAdapterKey() string {
	return pointer.DerefOrZero(f.adapterKey)
}

type NetworkAdapterRepository interface {
	Any(ctx context.Context, filter *NetworkAdapterFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkAdapterFilter) (*models.NetworkAdapter, error)
	First(ctx context.Context, filter *NetworkAdapterFilter) (*models.NetworkAdapter, error)
	Find(ctx context.Context, id uuid.UUID) (*models.NetworkAdapter, error)
	List(ctx context.Context, filter *NetworkAdapterFilter) ([]*models.NetworkAdapter, error)
	Insert(networkAdapter *models.NetworkAdapter)
	Update(networkAdapter *models.NetworkAdapter)
	Delete(networkAdapter *models.NetworkAdapter)
}
