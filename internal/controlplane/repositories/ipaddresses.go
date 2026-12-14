package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type IPAddressFilter struct {
	id                      *uuid.UUID
	networkID               *uuid.UUID
	networkAdapterID        *uuid.UUID
	desiredNetworkAdapterID *uuid.UUID
	address                 *string
	free                    bool
	kind                    *models.IPAddressKind
	name                    *string
	diverged                bool
}

func NewIPAddressFilter() *IPAddressFilter {
	return &IPAddressFilter{}
}

func (f *IPAddressFilter) clone() *IPAddressFilter {
	clone := *f
	return &clone
}

func (f *IPAddressFilter) WithID(id uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *IPAddressFilter) HasID() bool {
	return f.id != nil
}

func (f *IPAddressFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *IPAddressFilter) WithNetworkID(networkID uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.networkID = &networkID

	return result
}

func (f *IPAddressFilter) HasNetworkID() bool {
	return f.networkID != nil
}

func (f *IPAddressFilter) GetNetworkID() uuid.UUID {
	return pointer.DerefOrZero(f.networkID)
}

func (f *IPAddressFilter) WithNetworkAdapterID(networkAdapterID uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.networkAdapterID = &networkAdapterID

	return result
}

func (f *IPAddressFilter) HasNetworkAdapterID() bool {
	return f.networkAdapterID != nil
}

func (f *IPAddressFilter) GetNetworkAdapterID() uuid.UUID {
	return pointer.DerefOrZero(f.networkAdapterID)
}

func (f *IPAddressFilter) WithDesiredNetworkAdapterID(desiredNetworkAdapterID uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.desiredNetworkAdapterID = &desiredNetworkAdapterID

	return result
}

func (f *IPAddressFilter) HasDesiredNetworkAdapterID() bool {
	return f.desiredNetworkAdapterID != nil
}

func (f *IPAddressFilter) GetDesiredNetworkAdapterID() uuid.UUID {
	return pointer.DerefOrZero(f.desiredNetworkAdapterID)
}

func (f *IPAddressFilter) WithAddress(address string) *IPAddressFilter {
	result := f.clone()
	result.address = &address

	return result
}

func (f *IPAddressFilter) HasAddress() bool {
	return f.address != nil
}

func (f *IPAddressFilter) GetAddress() string {
	return pointer.DerefOrZero(f.address)
}

func (f *IPAddressFilter) WithFree() *IPAddressFilter {
	result := f.clone()
	result.free = true

	return result
}

func (f *IPAddressFilter) IsFree() bool {
	return f.free
}

func (f *IPAddressFilter) WithKind(kind models.IPAddressKind) *IPAddressFilter {
	result := f.clone()
	result.kind = &kind

	return result
}

func (f *IPAddressFilter) HasKind() bool {
	return f.kind != nil
}

func (f *IPAddressFilter) GetKind() models.IPAddressKind {
	return pointer.DerefOrZero(f.kind)
}

func (f *IPAddressFilter) WithDiverged() *IPAddressFilter {
	result := f.clone()
	result.diverged = true

	return result
}

func (f *IPAddressFilter) IsDiverged() bool {
	return f.diverged
}

func (f *IPAddressFilter) WithName(name string) *IPAddressFilter {
	result := f.clone()
	result.name = &name

	return result
}

func (f *IPAddressFilter) HasName() bool {
	return f.name != nil
}

func (f *IPAddressFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

type IPAddressRepository interface {
	Any(ctx context.Context, filter *IPAddressFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *IPAddressFilter) (*models.IPAddress, error)
	First(ctx context.Context, filter *IPAddressFilter) (*models.IPAddress, error)
	Find(ctx context.Context, id uuid.UUID) (*models.IPAddress, error)
	List(ctx context.Context, filter *IPAddressFilter) ([]*models.IPAddress, error)
	Insert(address *models.IPAddress)
	Update(address *models.IPAddress)
	Delete(address *models.IPAddress)
}
