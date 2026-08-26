package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type IpAddressChange int

const (
	IpAddressNetworkAdapterIdChange IpAddressChange = iota
)

type IpAddress struct {
	Base
	change.List[IpAddressChange]

	networkId uuid.UUID
	address   string

	networkAdapterId *uuid.UUID
}

func NewIpAddress(networkId uuid.UUID, address string) *IpAddress {
	return &IpAddress{
		Base:      NewBase(),
		List:      change.NewChanges[IpAddressChange](),
		networkId: networkId,
		address:   address,
	}
}

func NewIpAddressFromDB(networkId uuid.UUID, address string, networkAdapterId *uuid.UUID, base Base) *IpAddress {
	return &IpAddress{
		Base:             base,
		List:             change.NewChanges[IpAddressChange](),
		networkId:        networkId,
		address:          address,
		networkAdapterId: networkAdapterId,
	}
}

func (a *IpAddress) GetNetworkId() uuid.UUID {
	return a.networkId
}

func (a *IpAddress) GetAddress() string {
	return a.address
}

func (a *IpAddress) GetNetworkAdapterId() *uuid.UUID {
	return a.networkAdapterId
}

func (a *IpAddress) SetNetworkAdapterId(networkAdapterId *uuid.UUID) {
	if a.networkAdapterId == networkAdapterId {
		return
	}

	a.networkAdapterId = networkAdapterId
	a.TrackChange(IpAddressNetworkAdapterIdChange)
}

type IpAddressFilter struct {
	id               *uuid.UUID
	networkId        *uuid.UUID
	networkAdapterId *uuid.UUID
	address          *string
	free             bool
}

func NewIpAddressFilter() *IpAddressFilter {
	return &IpAddressFilter{}
}

func (f *IpAddressFilter) clone() *IpAddressFilter {
	clone := *f
	return &clone
}

func (f *IpAddressFilter) WithId(id uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *IpAddressFilter) HasId() bool {
	return f.id != nil
}

func (f *IpAddressFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *IpAddressFilter) WithNetworkId(networkId uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.networkId = &networkId
	return result
}

func (f *IpAddressFilter) HasNetworkId() bool {
	return f.networkId != nil
}

func (f *IpAddressFilter) GetNetworkId() uuid.UUID {
	return pointer.DerefOrZero(f.networkId)
}

func (f *IpAddressFilter) WithNetworkAdapterId(networkAdapterId uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.networkAdapterId = &networkAdapterId
	return result
}

func (f *IpAddressFilter) HasNetworkAdapterId() bool {
	return f.networkAdapterId != nil
}

func (f *IpAddressFilter) GetNetworkAdapterId() uuid.UUID {
	return pointer.DerefOrZero(f.networkAdapterId)
}

func (f *IpAddressFilter) WithAddress(address string) *IpAddressFilter {
	result := f.clone()
	result.address = &address
	return result
}

func (f *IpAddressFilter) HasAddress() bool {
	return f.address != nil
}

func (f *IpAddressFilter) GetAddress() string {
	return pointer.DerefOrZero(f.address)
}

func (f *IpAddressFilter) WithFree() *IpAddressFilter {
	result := f.clone()
	result.free = true
	return result
}

func (f *IpAddressFilter) IsFree() bool {
	return f.free
}

var ErrIpAddressNotFound = errors.New("ip address not found")

type IpAddressRepository interface {
	Any(ctx context.Context, filter *IpAddressFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *IpAddressFilter) (*IpAddress, error)
	First(ctx context.Context, filter *IpAddressFilter) (*IpAddress, error)
	Find(ctx context.Context, id uuid.UUID) (*IpAddress, error)
	List(ctx context.Context, filter *IpAddressFilter) ([]*IpAddress, error)
	Insert(address *IpAddress)
	Update(address *IpAddress)
	Delete(address *IpAddress)
}
