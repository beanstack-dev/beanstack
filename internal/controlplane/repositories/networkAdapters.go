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
