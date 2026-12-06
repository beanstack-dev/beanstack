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

	vmID        *uuid.UUID
	microVMID   *uuid.UUID
	containerID *uuid.UUID
	networkID   uuid.UUID

	adapterKey        string
	macAddress        string
	fixedAddresses    []string
	floatingAddresses []string
	configVersion     uint64
}

func NewVMNetworkAdapter(
	id uuid.UUID,
	vmID uuid.UUID,
	networkID uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              NewBaseWithID(id),
		List:              change.NewChanges[NetworkAdapterChange](),
		vmID:              &vmID,
		networkID:         networkID,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func NewMicroVMNetworkAdapter(
	id uuid.UUID,
	microVMID uuid.UUID,
	networkID uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              NewBaseWithID(id),
		List:              change.NewChanges[NetworkAdapterChange](),
		microVMID:         &microVMID,
		networkID:         networkID,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func NewContainerNetworkAdapter(
	id uuid.UUID,
	containerID uuid.UUID,
	networkID uuid.UUID,
	adapterKey string,
	macAddress string,
	fixedAddresses []string,
	floatingAddresses []string,
	configVersion uint64,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:              NewBaseWithID(id),
		List:              change.NewChanges[NetworkAdapterChange](),
		containerID:       &containerID,
		networkID:         networkID,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func NewNetworkAdapterFromDB(
	vmID *uuid.UUID,
	microVMID *uuid.UUID,
	containerID *uuid.UUID,
	networkID uuid.UUID,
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
		vmID:              vmID,
		microVMID:         microVMID,
		containerID:       containerID,
		networkID:         networkID,
		adapterKey:        adapterKey,
		macAddress:        macAddress,
		fixedAddresses:    fixedAddresses,
		floatingAddresses: floatingAddresses,
		configVersion:     configVersion,
	}
}

func (a *NetworkAdapter) GetVMID() *uuid.UUID {
	return a.vmID
}

func (a *NetworkAdapter) GetMicroVMID() *uuid.UUID {
	return a.microVMID
}

func (a *NetworkAdapter) GetContainerID() *uuid.UUID {
	return a.containerID
}

func (a *NetworkAdapter) GetNetworkID() uuid.UUID {
	return a.networkID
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
