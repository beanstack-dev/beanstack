package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type NetworkAdapterChange int

const (
	NetworkAdapterConfigVersionChange NetworkAdapterChange = iota
)

type NetworkAdapter struct {
	Base
	change.List[NetworkAdapterChange]

	instanceId    uuid.UUID
	networkId     uuid.UUID
	macAddress    string
	aliases       []string
	configVersion int
}

func NewNetworkAdapter(instanceId uuid.UUID, networkId uuid.UUID, macAddress string, aliases []string) *NetworkAdapter {
	return &NetworkAdapter{
		Base:          NewBase(),
		List:          change.NewChanges[NetworkAdapterChange](),
		instanceId:    instanceId,
		networkId:     networkId,
		macAddress:    macAddress,
		aliases:       aliases,
		configVersion: 1,
	}
}

func NewNetworkAdapterFromDB(base Base, instanceId uuid.UUID, networkId uuid.UUID, macAddress string, aliases []string, configVersion int) *NetworkAdapter {
	return &NetworkAdapter{
		Base:          base,
		List:          change.NewChanges[NetworkAdapterChange](),
		instanceId:    instanceId,
		networkId:     networkId,
		macAddress:    macAddress,
		aliases:       aliases,
		configVersion: configVersion,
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

func (a *NetworkAdapter) GetConfigVersion() int {
	return a.configVersion
}

func (a *NetworkAdapter) SetConfigVersion(configVersion int) {
	if a.configVersion == configVersion {
		return
	}

	a.configVersion = configVersion
	a.TrackChange(NetworkAdapterConfigVersionChange)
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
	Update(networkAdapter *NetworkAdapter)
	Delete(networkAdapter *NetworkAdapter)
}
