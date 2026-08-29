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
	macAddress string
	aliases    []string
}

func NewNetworkAdapter(instanceId uuid.UUID, networkId uuid.UUID, macAddress string, aliases []string) *NetworkAdapter {
	return &NetworkAdapter{
		Base:       NewBase(),
		instanceId: instanceId,
		networkId:  networkId,
		macAddress: macAddress,
		aliases:    aliases,
	}
}

func NewNetworkAdapterFromDB(base Base, instanceId uuid.UUID, networkId uuid.UUID, macAddress string, aliases []string) *NetworkAdapter {
	return &NetworkAdapter{
		Base:       base,
		instanceId: instanceId,
		networkId:  networkId,
		macAddress: macAddress,
		aliases:    aliases,
	}
}

func (a *NetworkAdapter) GetInstanceId() uuid.UUID {
	return a.instanceId
}

func (a *NetworkAdapter) GetNetworkId() uuid.UUID {
	return a.networkId
}

func (a *NetworkAdapter) GetMacAddress() string {
	return a.macAddress
}

func (a *NetworkAdapter) GetAliases() []string {
	return a.aliases
}

type NetworkAdapterFilter struct {
	Id         *uuid.UUID
	InstanceId *uuid.UUID
	NetworkId  *uuid.UUID
	NetworkIds *[]uuid.UUID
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
	result.Id = &id
	return result
}

func (f *NetworkAdapterFilter) HasId() bool {
	return f.Id != nil
}

func (f *NetworkAdapterFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.Id)
}

func (f *NetworkAdapterFilter) WithInstanceId(instanceId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.InstanceId = &instanceId
	return result
}

func (f *NetworkAdapterFilter) HasInstanceId() bool {
	return f.InstanceId != nil
}

func (f *NetworkAdapterFilter) GetInstanceId() uuid.UUID {
	return pointer.DerefOrZero(f.InstanceId)
}

func (f *NetworkAdapterFilter) WithNetworkId(networkId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.NetworkId = &networkId
	return result
}

func (f *NetworkAdapterFilter) HasNetworkId() bool {
	return f.NetworkId != nil
}

func (f *NetworkAdapterFilter) GetNetworkId() uuid.UUID {
	return pointer.DerefOrZero(f.NetworkId)
}

func (f *NetworkAdapterFilter) WithNetworkIds(networkIds []uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.NetworkIds = &networkIds
	return result
}

func (f *NetworkAdapterFilter) HasNetworkIds() bool {
	return f.NetworkIds != nil
}

func (f *NetworkAdapterFilter) GetNetworkIds() []uuid.UUID {
	return pointer.DerefOrZero(f.NetworkIds)
}

var ErrNetworkAdapterNotFound = errors.New("network adapter not found")

type NetworkAdapterRepository interface {
	Any(ctx context.Context, filter *NetworkAdapterFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	First(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	List(ctx context.Context, filter *NetworkAdapterFilter) ([]*NetworkAdapter, error)
	Insert(networkAdapter *NetworkAdapter)
	Delete(networkAdapter *NetworkAdapter)
}
