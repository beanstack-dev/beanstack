package models

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"errors"

	"github.com/google/uuid"
)

type IPAddressChange int

const (
	IPAddressNetworkAdapterIDChange IPAddressChange = iota
	IPAddressDesiredNetworkAdapterIDChange
	IPAddressStatusErrorChange
	IPAddressKindChange
	IPAddressNameChange
)

type IPAddressKind string

const (
	IPAddressKindFixed    IPAddressKind = "fixed"
	IPAddressKindFloating IPAddressKind = "floating"
)

type IPAddress struct {
	Base
	change.List[IPAddressChange]

	kind IPAddressKind
	name *string

	networkID *uuid.UUID
	address   string

	statusError *string

	networkAdapterID        *uuid.UUID
	desiredNetworkAdapterID *uuid.UUID
}

func NewIPAddress(networkID uuid.UUID, address string) *IPAddress {
	return &IPAddress{
		Base:      NewBase(),
		List:      change.NewChanges[IPAddressChange](),
		kind:      IPAddressKindFixed,
		networkID: &networkID,
		address:   address,
	}
}

func NewFloatingIPAddress(name string, networkID *uuid.UUID, address string) *IPAddress {
	return &IPAddress{
		Base:      NewBase(),
		List:      change.NewChanges[IPAddressChange](),
		kind:      IPAddressKindFloating,
		name:      &name,
		networkID: networkID,
		address:   address,
	}
}

func NewIPAddressFromDB(kind IPAddressKind, name *string, networkID *uuid.UUID, address string, statusError *string, networkAdapterID *uuid.UUID, desiredNetworkAdapterID *uuid.UUID, base Base) *IPAddress {
	return &IPAddress{
		Base:                    base,
		List:                    change.NewChanges[IPAddressChange](),
		kind:                    kind,
		name:                    name,
		networkID:               networkID,
		address:                 address,
		statusError:             statusError,
		networkAdapterID:        networkAdapterID,
		desiredNetworkAdapterID: desiredNetworkAdapterID,
	}
}

func (a *IPAddress) GetKind() IPAddressKind {
	return a.kind
}

func (a *IPAddress) ConvertToFloating(name string) {
	a.kind = IPAddressKindFloating
	a.TrackChange(IPAddressKindChange)

	a.name = &name
	a.TrackChange(IPAddressNameChange)
}

func (a *IPAddress) GetName() *string {
	return a.name
}

func (a *IPAddress) GetNetworkID() *uuid.UUID {
	return a.networkID
}

func (a *IPAddress) GetStatusError() *string {
	return a.statusError
}

func (a *IPAddress) SetStatusError(statusError *string) {
	if pointer.DerefOrZero(a.statusError) == pointer.DerefOrZero(statusError) {
		return
	}

	a.statusError = statusError
	a.TrackChange(IPAddressStatusErrorChange)
}

func (a *IPAddress) GetAddress() string {
	return a.address
}

func (a *IPAddress) GetNetworkAdapterID() *uuid.UUID {
	return a.networkAdapterID
}

func (a *IPAddress) SetNetworkAdapterID(networkAdapterID *uuid.UUID) {
	if pointer.DerefOrZero(a.networkAdapterID) == pointer.DerefOrZero(networkAdapterID) {
		return
	}

	a.networkAdapterID = networkAdapterID
	a.TrackChange(IPAddressNetworkAdapterIDChange)
}

func (a *IPAddress) GetDesiredNetworkAdapterID() *uuid.UUID {
	return a.desiredNetworkAdapterID
}

func (a *IPAddress) SetDesiredNetworkAdapterID(desiredNetworkAdapterID *uuid.UUID) {
	if pointer.DerefOrZero(a.desiredNetworkAdapterID) == pointer.DerefOrZero(desiredNetworkAdapterID) {
		return
	}

	a.desiredNetworkAdapterID = desiredNetworkAdapterID
	a.TrackChange(IPAddressDesiredNetworkAdapterIDChange)
}

var ErrIPAddressNotFound = errors.New("ip address not found")

var ErrVipNotFound = errors.New("vip not found")

var ErrIPAddressContended = errors.New("address contended")

var (
	ErrVipNameTaken            = errors.New("a vip with this name already exists")
	ErrExternalVipAddressTaken = errors.New("an external vip with this address already exists")
)
