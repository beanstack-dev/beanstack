package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type IpAddressChange int

const (
	IpAddressNetworkAdapterIdChange IpAddressChange = iota
	IpAddressDesiredNetworkAdapterIdChange
	IpAddressStatusChange
	IpAddressStatusErrorChange
	IpAddressKindChange
	IpAddressNameChange
)

type IpAddressKind string

const (
	IpAddressKindFixed    IpAddressKind = "fixed"
	IpAddressKindFloating IpAddressKind = "floating"
)

type IpAddressStatus string

const (
	IpAddressStatusReady   IpAddressStatus = "ready"
	IpAddressStatusPending IpAddressStatus = "pending"
)

type IpAddress struct {
	Base
	change.List[IpAddressChange]

	kind IpAddressKind
	name *string

	networkId *uuid.UUID
	address   string

	status      IpAddressStatus
	statusError *string

	networkAdapterId        *uuid.UUID
	desiredNetworkAdapterId *uuid.UUID
}

func NewIpAddress(networkId uuid.UUID, address string) *IpAddress {
	return &IpAddress{
		Base:      NewBase(),
		List:      change.NewChanges[IpAddressChange](),
		kind:      IpAddressKindFixed,
		networkId: &networkId,
		address:   address,
		status:    IpAddressStatusReady,
	}
}

func NewFloatingIpAddress(name string, networkId *uuid.UUID, address string) *IpAddress {
	return &IpAddress{
		Base:      NewBase(),
		List:      change.NewChanges[IpAddressChange](),
		kind:      IpAddressKindFloating,
		name:      &name,
		networkId: networkId,
		address:   address,
		status:    IpAddressStatusReady,
	}
}

func NewIpAddressFromDB(kind IpAddressKind, name *string, networkId *uuid.UUID, address string, status IpAddressStatus, statusError *string, networkAdapterId *uuid.UUID, desiredNetworkAdapterId *uuid.UUID, base Base) *IpAddress {
	return &IpAddress{
		Base:                    base,
		List:                    change.NewChanges[IpAddressChange](),
		kind:                    kind,
		name:                    name,
		networkId:               networkId,
		address:                 address,
		status:                  status,
		statusError:             statusError,
		networkAdapterId:        networkAdapterId,
		desiredNetworkAdapterId: desiredNetworkAdapterId,
	}
}

func (a *IpAddress) GetKind() IpAddressKind {
	return a.kind
}

func (a *IpAddress) ConvertToFloating(name string) {
	a.kind = IpAddressKindFloating
	a.TrackChange(IpAddressKindChange)

	a.name = &name
	a.TrackChange(IpAddressNameChange)
}

func (a *IpAddress) GetName() *string {
	return a.name
}

func (a *IpAddress) GetNetworkId() *uuid.UUID {
	return a.networkId
}

func (a *IpAddress) GetStatus() IpAddressStatus {
	return a.status
}

func (a *IpAddress) SetStatus(status IpAddressStatus) {
	if a.status == status {
		return
	}

	a.status = status
	a.TrackChange(IpAddressStatusChange)
}

func (a *IpAddress) GetStatusError() *string {
	return a.statusError
}

func (a *IpAddress) SetStatusError(statusError *string) {
	if pointer.DerefOrZero(a.statusError) == pointer.DerefOrZero(statusError) {
		return
	}

	a.statusError = statusError
	a.TrackChange(IpAddressStatusErrorChange)
}

func (a *IpAddress) GetAddress() string {
	return a.address
}

func (a *IpAddress) GetNetworkAdapterId() *uuid.UUID {
	return a.networkAdapterId
}

func (a *IpAddress) SetNetworkAdapterId(networkAdapterId *uuid.UUID) {
	if pointer.DerefOrZero(a.networkAdapterId) == pointer.DerefOrZero(networkAdapterId) {
		return
	}

	a.networkAdapterId = networkAdapterId
	a.TrackChange(IpAddressNetworkAdapterIdChange)
}

func (a *IpAddress) GetDesiredNetworkAdapterId() *uuid.UUID {
	return a.desiredNetworkAdapterId
}

func (a *IpAddress) SetDesiredNetworkAdapterId(desiredNetworkAdapterId *uuid.UUID) {
	if pointer.DerefOrZero(a.desiredNetworkAdapterId) == pointer.DerefOrZero(desiredNetworkAdapterId) {
		return
	}

	a.desiredNetworkAdapterId = desiredNetworkAdapterId
	a.TrackChange(IpAddressDesiredNetworkAdapterIdChange)
}

type IpAddressFilter struct {
	id                      *uuid.UUID
	networkId               *uuid.UUID
	networkAdapterId        *uuid.UUID
	desiredNetworkAdapterId *uuid.UUID
	address                 *string
	free                    bool
	kind                    *IpAddressKind
	name                    *string
}

func NewIpAddressFilter() *IpAddressFilter {
	return &IpAddressFilter{}
}

func (f *IpAddressFilter) clone() *IpAddressFilter {
	clone := *f
	return &clone
}

func (f *IpAddressFilter) WithId(id uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *IpAddressFilter) HasId() bool {
	return f.id != nil
}

func (f *IpAddressFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *IpAddressFilter) WithNetworkId(networkId uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.networkId = &networkId
	return result
}

func (f *IpAddressFilter) HasNetworkId() bool {
	return f.networkId != nil
}

func (f *IpAddressFilter) GetNetworkId() uuid.UUID {
	return pointer.DerefOrZero(f.networkId)
}

func (f *IpAddressFilter) WithNetworkAdapterId(networkAdapterId uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.networkAdapterId = &networkAdapterId
	return result
}

func (f *IpAddressFilter) HasNetworkAdapterId() bool {
	return f.networkAdapterId != nil
}

func (f *IpAddressFilter) GetNetworkAdapterId() uuid.UUID {
	return pointer.DerefOrZero(f.networkAdapterId)
}

func (f *IpAddressFilter) WithDesiredNetworkAdapterId(desiredNetworkAdapterId uuid.UUID) *IpAddressFilter {
	result := f.clone()
	result.desiredNetworkAdapterId = &desiredNetworkAdapterId
	return result
}

func (f *IpAddressFilter) HasDesiredNetworkAdapterId() bool {
	return f.desiredNetworkAdapterId != nil
}

func (f *IpAddressFilter) GetDesiredNetworkAdapterId() uuid.UUID {
	return pointer.DerefOrZero(f.desiredNetworkAdapterId)
}

func (f *IpAddressFilter) WithAddress(address string) *IpAddressFilter {
	result := f.clone()
	result.address = &address
	return result
}

func (f *IpAddressFilter) HasAddress() bool {
	return f.address != nil
}

func (f *IpAddressFilter) GetAddress() string {
	return pointer.DerefOrZero(f.address)
}

func (f *IpAddressFilter) WithFree() *IpAddressFilter {
	result := f.clone()
	result.free = true
	return result
}

func (f *IpAddressFilter) IsFree() bool {
	return f.free
}

func (f *IpAddressFilter) WithKind(kind IpAddressKind) *IpAddressFilter {
	result := f.clone()
	result.kind = &kind
	return result
}

func (f *IpAddressFilter) HasKind() bool {
	return f.kind != nil
}

func (f *IpAddressFilter) GetKind() IpAddressKind {
	return pointer.DerefOrZero(f.kind)
}

func (f *IpAddressFilter) WithName(name string) *IpAddressFilter {
	result := f.clone()
	result.name = &name
	return result
}

func (f *IpAddressFilter) HasName() bool {
	return f.name != nil
}

func (f *IpAddressFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

var ErrIpAddressNotFound = errors.New("ip address not found")

type IpAddressRepository interface {
	Any(ctx context.Context, filter *IpAddressFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *IpAddressFilter) (*IpAddress, error)
	First(ctx context.Context, filter *IpAddressFilter) (*IpAddress, error)
	Find(ctx context.Context, id uuid.UUID) (*IpAddress, error)
	List(ctx context.Context, filter *IpAddressFilter) ([]*IpAddress, error)
	Insert(address *IpAddress)
	Update(address *IpAddress)
	Delete(address *IpAddress)
}
