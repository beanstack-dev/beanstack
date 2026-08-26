package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type NetworkAdapter struct {
	Base

	vmId        *uuid.UUID
	microVmId   *uuid.UUID
	containerId *uuid.UUID
	networkId   uuid.UUID

	adapterName string
	macAddress  string
	addresses   []string
}

func NewVmNetworkAdapter(
	vmId uuid.UUID,
	networkId uuid.UUID,
	adapterName string,
	macAddress string,
	addresses []string,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:        NewBase(),
		vmId:        &vmId,
		networkId:   networkId,
		adapterName: adapterName,
		macAddress:  macAddress,
		addresses:   addresses,
	}
}

func NewMicroVmNetworkAdapter(
	microVmId uuid.UUID,
	networkId uuid.UUID,
	adapterName string,
	macAddress string,
	addresses []string,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:        NewBase(),
		microVmId:   &microVmId,
		networkId:   networkId,
		adapterName: adapterName,
		macAddress:  macAddress,
		addresses:   addresses,
	}
}

func NewContainerNetworkAdapter(
	containerId uuid.UUID,
	networkId uuid.UUID,
	adapterName string,
	macAddress string,
	addresses []string,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:        NewBase(),
		containerId: &containerId,
		networkId:   networkId,
		adapterName: adapterName,
		macAddress:  macAddress,
		addresses:   addresses,
	}
}

func NewNetworkAdapterFromDB(
	vmId *uuid.UUID,
	microVmId *uuid.UUID,
	containerId *uuid.UUID,
	networkId uuid.UUID,
	adapterName string,
	macAddress string,
	addresses []string,
	base Base,
) *NetworkAdapter {
	return &NetworkAdapter{
		Base:        base,
		vmId:        vmId,
		microVmId:   microVmId,
		containerId: containerId,
		networkId:   networkId,
		adapterName: adapterName,
		macAddress:  macAddress,
		addresses:   addresses,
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

func (a *NetworkAdapter) GetAdapterName() string {
	return a.adapterName
}

func (a *NetworkAdapter) GetMacAddress() string {
	return a.macAddress
}

func (a *NetworkAdapter) GetAddresses() []string {
	return a.addresses
}

type NetworkAdapterFilter struct {
	id          *uuid.UUID
	vmId        *uuid.UUID
	microVmId   *uuid.UUID
	networkId   *uuid.UUID
	adapterName *string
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

func (f *NetworkAdapterFilter) WithAdapterName(adapterName string) *NetworkAdapterFilter {
	result := f.clone()
	result.adapterName = &adapterName
	return result
}

func (f *NetworkAdapterFilter) HasAdapterName() bool {
	return f.adapterName != nil
}

func (f *NetworkAdapterFilter) GetAdapterName() string {
	return pointer.DerefOrZero(f.adapterName)
}

var ErrNetworkAdapterNotFound = errors.New("network adapter not found")

type NetworkAdapterRepository interface {
	Any(ctx context.Context, filter *NetworkAdapterFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	First(ctx context.Context, filter *NetworkAdapterFilter) (*NetworkAdapter, error)
	Find(ctx context.Context, id uuid.UUID) (*NetworkAdapter, error)
	List(ctx context.Context, filter *NetworkAdapterFilter) ([]*NetworkAdapter, error)
	Insert(networkAdapter *NetworkAdapter)
	Delete(networkAdapter *NetworkAdapter)
}
