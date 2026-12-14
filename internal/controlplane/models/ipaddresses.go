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

var (
	ErrVipOnUnmanagedNetwork            = errors.New("vips cannot be created on a network with IPAM_MODE_UNMANAGED")
	ErrNetworkOnlyForExternalVips       = errors.New("network applies only to external vips, this vip is bound to its network")
	ErrVipAttached                      = errors.New("vip is attached, detach it first")
	ErrExternalVipNotAttachable         = errors.New("attaching external vips is not supported yet")
	ErrVipOnContainer                   = errors.New("vips cannot be attached to containers yet, a container cannot configure the address itself and beanstack does not apply it live")
	ErrInstanceHasNoAdapterOnVipNetwork = errors.New("instance has no adapter on the vip's network")
	ErrVipHeldByAnotherInstance         = errors.New("vip is attached to another instance, use take to move it")
	ErrSubnetExhausted                  = errors.New("no free address left in the subnet")
	ErrAddressInvalid                   = errors.New("address is not a valid address")
	ErrAddressOutsideSubnet             = errors.New("address is outside the network's subnet")
	ErrAddressIsNetworkAddress          = errors.New("address is the network's network address")
	ErrAddressIsGateway                 = errors.New("address is the network's gateway")
	ErrAddressIsBroadcast               = errors.New("address is the network's broadcast address")
	ErrAddressIsVip                     = errors.New("address is already a vip on the network")
	ErrAddressInUse                     = errors.New("address is already in use on the network")
	ErrManualAddressMissing             = errors.New("the network uses IPAM_MODE_MANUAL, an address must be supplied")
	ErrUnmanagedAddressSupplied         = errors.New("the network uses IPAM_MODE_UNMANAGED, addresses cannot be supplied")
	ErrNoSubnetToAllocateFrom           = errors.New("the network has no subnet to allocate an address from, supply one")
)
