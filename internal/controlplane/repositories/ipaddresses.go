package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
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

type IPAddressFilter struct {
	id                      *uuid.UUID
	networkID               *uuid.UUID
	networkAdapterID        *uuid.UUID
	desiredNetworkAdapterID *uuid.UUID
	address                 *string
	free                    bool
	kind                    *IPAddressKind
	name                    *string
	diverged                bool
}

func NewIPAddressFilter() *IPAddressFilter {
	return &IPAddressFilter{}
}

func (f *IPAddressFilter) clone() *IPAddressFilter {
	clone := *f
	return &clone
}

func (f *IPAddressFilter) WithID(id uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *IPAddressFilter) HasID() bool {
	return f.id != nil
}

func (f *IPAddressFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *IPAddressFilter) WithNetworkID(networkID uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.networkID = &networkID

	return result
}

func (f *IPAddressFilter) HasNetworkID() bool {
	return f.networkID != nil
}

func (f *IPAddressFilter) GetNetworkID() uuid.UUID {
	return pointer.DerefOrZero(f.networkID)
}

func (f *IPAddressFilter) WithNetworkAdapterID(networkAdapterID uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.networkAdapterID = &networkAdapterID

	return result
}

func (f *IPAddressFilter) HasNetworkAdapterID() bool {
	return f.networkAdapterID != nil
}

func (f *IPAddressFilter) GetNetworkAdapterID() uuid.UUID {
	return pointer.DerefOrZero(f.networkAdapterID)
}

func (f *IPAddressFilter) WithDesiredNetworkAdapterID(desiredNetworkAdapterID uuid.UUID) *IPAddressFilter {
	result := f.clone()
	result.desiredNetworkAdapterID = &desiredNetworkAdapterID

	return result
}

func (f *IPAddressFilter) HasDesiredNetworkAdapterID() bool {
	return f.desiredNetworkAdapterID != nil
}

func (f *IPAddressFilter) GetDesiredNetworkAdapterID() uuid.UUID {
	return pointer.DerefOrZero(f.desiredNetworkAdapterID)
}

func (f *IPAddressFilter) WithAddress(address string) *IPAddressFilter {
	result := f.clone()
	result.address = &address

	return result
}

func (f *IPAddressFilter) HasAddress() bool {
	return f.address != nil
}

func (f *IPAddressFilter) GetAddress() string {
	return pointer.DerefOrZero(f.address)
}

func (f *IPAddressFilter) WithFree() *IPAddressFilter {
	result := f.clone()
	result.free = true

	return result
}

func (f *IPAddressFilter) IsFree() bool {
	return f.free
}

func (f *IPAddressFilter) WithKind(kind IPAddressKind) *IPAddressFilter {
	result := f.clone()
	result.kind = &kind

	return result
}

func (f *IPAddressFilter) HasKind() bool {
	return f.kind != nil
}

func (f *IPAddressFilter) GetKind() IPAddressKind {
	return pointer.DerefOrZero(f.kind)
}

func (f *IPAddressFilter) WithDiverged() *IPAddressFilter {
	result := f.clone()
	result.diverged = true

	return result
}

func (f *IPAddressFilter) IsDiverged() bool {
	return f.diverged
}

func (f *IPAddressFilter) WithName(name string) *IPAddressFilter {
	result := f.clone()
	result.name = &name

	return result
}

func (f *IPAddressFilter) HasName() bool {
	return f.name != nil
}

func (f *IPAddressFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

var ErrIPAddressNotFound = errors.New("ip address not found")

var ErrVipNotFound = errors.New("vip not found")

var ErrIPAddressContended = errors.New("address contended")

var (
	ErrVipNameTaken            = errors.New("a vip with this name already exists")
	ErrExternalVipAddressTaken = errors.New("an external vip with this address already exists")
)

type IPAddressRepository interface {
	Any(ctx context.Context, filter *IPAddressFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *IPAddressFilter) (*IPAddress, error)
	First(ctx context.Context, filter *IPAddressFilter) (*IPAddress, error)
	Find(ctx context.Context, id uuid.UUID) (*IPAddress, error)
	List(ctx context.Context, filter *IPAddressFilter) ([]*IPAddress, error)
	Insert(address *IPAddress)
	Update(address *IPAddress)
	Delete(address *IPAddress)
}
