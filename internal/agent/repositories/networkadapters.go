package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
)

type NetworkAdapterChange int

const (
	NetworkAdapterFixedAddressesChange NetworkAdapterChange = iota
	NetworkAdapterFloatingAddressesChange
	NetworkAdapterConfigVersionChange
)

type NetworkAdapter struct {
	Base
	change.List[NetworkAdapterChange]

	vmId        *uuid.UUID
	microVmId   *uuid.UUID
	containerId *uuid.UUID
	networkId   uuid.UUID

	adapterKey        string
	macAddress        string
	fixedAddresses    []string
	floatingAddresses []string
	configVersion     uint64
}

func NewVmNetworkAdapter(
	id uuid.UUID,
	vmId uuid.UUID,
	networkId uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              NewBaseWithId(id),
		List:              change.NewChanges[NetworkAdapterChange](),
		vmId:              &vmId,
		networkId:         networkId,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func NewMicroVmNetworkAdapter(
	id uuid.UUID,
	microVmId uuid.UUID,
	networkId uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              NewBaseWithId(id),
		List:              change.NewChanges[NetworkAdapterChange](),
		microVmId:         &microVmId,
		networkId:         networkId,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func NewContainerNetworkAdapter(
	id uuid.UUID,
	containerId uuid.UUID,
	networkId uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              NewBaseWithId(id),
		List:              change.NewChanges[NetworkAdapterChange](),
		containerId:       &containerId,
		networkId:         networkId,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func NewNetworkAdapterFromDB(
	vmId *uuid.UUID,
	microVmId *uuid.UUID,
	containerId *uuid.UUID,
	networkId uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
	base Base,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              base,
		List:              change.NewChanges[NetworkAdapterChange](),
		vmId:              vmId,
		microVmId:         microVmId,
		containerId:       containerId,
		networkId:         networkId,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func (a *NetworkAdapter) GetVmId() *uuid.UUID {
	return a.vmId
}

func (a *NetworkAdapter) GetMicroVmId() *uuid.UUID {
	return a.microVmId
}

func (a *NetworkAdapter) GetContainerId() *uuid.UUID {
	return a.containerId
}

func (a *NetworkAdapter) GetNetworkId() uuid.UUID {
	return a.networkId
}

func (a *NetworkAdapter) GetAdapterKey() string {
	return a.adapterKey
}

func (a *NetworkAdapter) GetMacAddress() string {
	return a.macAddress
}

func (a *NetworkAdapter) GetFixedAddresses() []string {
	return a.fixedAddresses
}

func (a *NetworkAdapter) SetFixedAddresses(addresses []string) {
	if slices.Equal(a.fixedAddresses, addresses) {
		return
	}

	a.fixedAddresses = addresses
	a.TrackChange(NetworkAdapterFixedAddressesChange)
}

func (a *NetworkAdapter) GetFloatingAddresses() []string {
	return a.floatingAddresses
}

func (a *NetworkAdapter) SetFloatingAddresses(addresses []string) {
	if slices.Equal(a.floatingAddresses, addresses) {
		return
	}

	a.floatingAddresses = addresses
	a.TrackChange(NetworkAdapterFloatingAddressesChange)
}

func (a *NetworkAdapter) GetConfigVersion() uint64 {
	return a.configVersion
}

func (a *NetworkAdapter) SetConfigVersion(configVersion uint64) {
	if a.configVersion == configVersion {
		return
	}

	a.configVersion = configVersion
	a.TrackChange(NetworkAdapterConfigVersionChange)
}

type NetworkAdapterFilter struct {
	id          *uuid.UUID
	vmId        *uuid.UUID
	microVmId   *uuid.UUID
	containerId *uuid.UUID
	networkId   *uuid.UUID
	adapterKey  *string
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

func (f *NetworkAdapterFilter) WithVmId(vmId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.vmId = &vmId

	return result
}

func (f *NetworkAdapterFilter) HasVmId() bool {
	return f.vmId != nil
}

func (f *NetworkAdapterFilter) GetVmId() uuid.UUID {
	return pointer.DerefOrZero(f.vmId)
}

func (f *NetworkAdapterFilter) WithMicroVmId(microVmId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.microVmId = &microVmId

	return result
}

func (f *NetworkAdapterFilter) HasMicroVmId() bool {
	return f.microVmId != nil
}

func (f *NetworkAdapterFilter) GetMicroVmId() uuid.UUID {
	return pointer.DerefOrZero(f.microVmId)
}

func (f *NetworkAdapterFilter) WithContainerId(containerId uuid.UUID) *NetworkAdapterFilter {
	result := f.clone()
	result.containerId = &containerId

	return result
}

func (f *NetworkAdapterFilter) HasContainerId() bool {
	return f.containerId != nil
}

func (f *NetworkAdapterFilter) GetContainerId() uuid.UUID {
	return pointer.DerefOrZero(f.containerId)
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

var ErrNetworkAdapterNotFound = errors.New("network adapter not found")

type NetworkAdapterRepository interface {
	Any(ctx context.Context, filter *NetworkAdapterFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	First(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	Find(ctx context.Context, id uuid.UUID) (*NetworkAdapter, error)
	List(ctx context.Context, filter *NetworkAdapterFilter) ([]*NetworkAdapter, error)
	Insert(networkAdapter *NetworkAdapter)
	Update(networkAdapter *NetworkAdapter)
	Delete(networkAdapter *NetworkAdapter)
}
