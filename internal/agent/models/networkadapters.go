package models

import (
	"beanstack/internal/utils/change"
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

var ErrNetworkAdapterNotFound = errors.New("network adapter not found")

var (
	ErrNetworkAdapterIDTaken  = errors.New("a network adapter with this id already exists")
	ErrNetworkAdapterKeyTaken = errors.New("a network adapter with this key already exists")
	ErrNetworkListedTwice     = errors.New("an instance can have only one adapter on a network")
)
