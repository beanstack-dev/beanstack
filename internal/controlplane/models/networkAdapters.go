package models

import (
	"beanstack/internal/utils/change"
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

	instanceID    uuid.UUID
	networkID     uuid.UUID
	macAddress    string
	aliases       []string
	configVersion int
}

func NewNetworkAdapter(instanceID uuid.UUID, networkID uuid.UUID, macAddress string, aliases []string) *NetworkAdapter {
	return &NetworkAdapter{
		Base:          NewBase(),
		List:          change.NewChanges[NetworkAdapterChange](),
		instanceID:    instanceID,
		networkID:     networkID,
		macAddress:    macAddress,
		aliases:       aliases,
		configVersion: 1,
	}
}

func NewNetworkAdapterFromDB(base Base, instanceID uuid.UUID, networkID uuid.UUID, macAddress string, aliases []string, configVersion int) *NetworkAdapter {
	return &NetworkAdapter{
		Base:          base,
		List:          change.NewChanges[NetworkAdapterChange](),
		instanceID:    instanceID,
		networkID:     networkID,
		macAddress:    macAddress,
		aliases:       aliases,
		configVersion: configVersion,
	}
}

func (a *NetworkAdapter) GetInstanceID() uuid.UUID {
	return a.instanceID
}

func (a *NetworkAdapter) GetNetworkID() uuid.UUID {
	return a.networkID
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

var ErrNetworkAdapterNotFound = errors.New("network adapter not found")

var ErrNetworkAdapterInUse = errors.New("network adapter is still in use")
