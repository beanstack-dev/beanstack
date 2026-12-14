package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type NetworkAdapterFilter struct {
	ID         *uuid.UUID
	InstanceID *uuid.UUID
	NetworkID  *uuid.UUID
	NetworkIDs *[]uuid.UUID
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
	result.ID = &id

	return result
}

func (f *NetworkAdapterFilter) HasID() bool {
	return f.ID != nil
}

func (f *NetworkAdapterFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.ID)
}

func (f *NetworkAdapterFilter) WithInstanceID(instanceID uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.InstanceID = &instanceID

	return result
}

func (f *NetworkAdapterFilter) HasInstanceID() bool {
	return f.InstanceID != nil
}

func (f *NetworkAdapterFilter) GetInstanceID() uuid.UUID {
	return pointer.DerefOrZero(f.InstanceID)
}

func (f *NetworkAdapterFilter) WithNetworkID(networkID uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.NetworkID = &networkID

	return result
}

func (f *NetworkAdapterFilter) HasNetworkID() bool {
	return f.NetworkID != nil
}

func (f *NetworkAdapterFilter) GetNetworkID() uuid.UUID {
	return pointer.DerefOrZero(f.NetworkID)
}

func (f *NetworkAdapterFilter) WithNetworkIDs(networkIDs []uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.NetworkIDs = &networkIDs

	return result
}

func (f *NetworkAdapterFilter) HasNetworkIDs() bool {
	return f.NetworkIDs != nil
}

func (f *NetworkAdapterFilter) GetNetworkIDs() []uuid.UUID {
	return pointer.DerefOrZero(f.NetworkIDs)
}

type NetworkAdapterRepository interface {
	Any(ctx context.Context, filter *NetworkAdapterFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkAdapterFilter) (*models.NetworkAdapter, error)
	First(ctx context.Context, filter *NetworkAdapterFilter) (*models.NetworkAdapter, error)
	List(ctx context.Context, filter *NetworkAdapterFilter) ([]*models.NetworkAdapter, error)
	Insert(networkAdapter *models.NetworkAdapter)
	Update(networkAdapter *models.NetworkAdapter)
	Delete(networkAdapter *models.NetworkAdapter)
}
