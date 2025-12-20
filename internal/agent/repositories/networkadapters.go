package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type NetworkAdapter struct {
	Base

	instanceId uuid.UUID
	networkId  uuid.UUID

	adapterName string
	macAddress  string
}

func NewNetworkAdapter(
	instanceId uuid.UUID,
	networkId uuid.UUID,
	adapterName string,
	macAddress string,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:        NewBase(),
		instanceId:  instanceId,
		networkId:   networkId,
		adapterName: adapterName,
		macAddress:  macAddress,
	}
}

func NewNetworkAdapterFromDB(
	instanceId uuid.UUID,
	networkId uuid.UUID,
	adapterName string,
	macAddress string,
	base Base,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:        base,
		instanceId:  instanceId,
		networkId:   networkId,
		adapterName: adapterName,
		macAddress:  macAddress,
	}
}

func (a *NetworkAdapter) GetInstanceId() uuid.UUID {
	return a.instanceId
}

func (a *NetworkAdapter) GetNetworkId() uuid.UUID {
	return a.networkId
}

func (a *NetworkAdapter) GetAdapterName() string {
	return a.adapterName
}

func (a *NetworkAdapter) GetMacAddress() string {
	return a.macAddress
}

type NetworkAdapterFilter struct {
	id         *uuid.UUID
	instanceId *uuid.UUID
	networkId  *uuid.UUID
}

func NewNetworkAdapterFilter() *NetworkAdapterFilter {
	return &NetworkAdapterFilter{}
}

func (f *NetworkAdapterFilter) clone() *NetworkAdapterFilter {
	clone := *f
	return &clone
}

func (f *NetworkAdapterFilter) WithId(id uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *NetworkAdapterFilter) HasId() bool {
	return f.id != nil
}

func (f *NetworkAdapterFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *NetworkAdapterFilter) WithInstanceId(instanceId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.instanceId = &instanceId
	return result
}

func (f *NetworkAdapterFilter) HasInstanceId() bool {
	return f.instanceId != nil
}

func (f *NetworkAdapterFilter) GetInstanceId() uuid.UUID {
	return pointer.DerefOrZero(f.instanceId)
}

func (f *NetworkAdapterFilter) WithNetworkId(networkId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.networkId = &networkId
	return result
}

func (f *NetworkAdapterFilter) HasNetworkId() bool {
	return f.networkId != nil
}

func (f *NetworkAdapterFilter) GetNetworkId() uuid.UUID {
	return pointer.DerefOrZero(f.networkId)
}

var ErrNetworkAdapterNotFound = errors.New("network adapter not found")

type NetworkAdapterRepository interface {
	Any(ctx context.Context, filter *NetworkAdapterFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	First(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	Find(ctx context.Context, id uuid.UUID) (*NetworkAdapter, error)
	Insert(ctx context.Context, networkAdapter *NetworkAdapter) error
}
