package repositories

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"reflect"

	"github.com/google/uuid"
)

type InstanceKind string

const (
	InstanceKindVm        InstanceKind = "vm"
	InstanceKindMicroVM   InstanceKind = "microvm"
	InstanceKindContainer InstanceKind = "container"
)

type InstanceChange int

const (
	InstanceReservationStatusChange InstanceChange = iota
	InstanceDesiredStateChange      InstanceChange = iota
	InstanceCurrentStateChange      InstanceChange = iota
	InstanceReservationErrorChange  InstanceChange = iota
)

type InstanceDetails interface {
	IsDirty() bool
}

type VmDetails struct {
	CloudInitMetaData      string `json:"cloudInitMetaData"`
	CloudInitVendorData    string `json:"cloudInitVendorData"`
	CloudInitUserData      string `json:"cloudInitUserData"`
	CloudInitNetworkConfig string `json:"cloudInitNetworkConfig"`
}

func NewVmDetails(
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
) *VmDetails {
	return &VmDetails{
		CloudInitMetaData:      cloudInitMetaData,
		CloudInitVendorData:    cloudInitVendorData,
		CloudInitUserData:      cloudInitUserData,
		CloudInitNetworkConfig: cloudInitNetworkConfig,
	}
}

func (d *VmDetails) IsDirty() bool {
	return false
}

type MicoVmDetails struct {
	KernelImageId          uuid.UUID `json:"kernelImageId"`
	CloudInitMetaData      string    `json:"cloudInitMetaData"`
	CloudInitVendorData    string    `json:"cloudInitVendorData"`
	CloudInitUserData      string    `json:"cloudInitUserData"`
	CloudInitNetworkConfig string    `json:"cloudInitNetworkConfig"`
}

func NewMicoVmDetails(
	kernelImageId uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
) *MicoVmDetails {
	return &MicoVmDetails{
		KernelImageId:          kernelImageId,
		CloudInitMetaData:      cloudInitMetaData,
		CloudInitVendorData:    cloudInitVendorData,
		CloudInitUserData:      cloudInitUserData,
		CloudInitNetworkConfig: cloudInitNetworkConfig,
	}
}

func (d *MicoVmDetails) IsDirty() bool {
	return false
}

type ContainerDetails struct {
	Process *ContainerDetailsProcess `json:"process"`
}

type ContainerDetailsProcess struct {
	Args            []string          `json:"args"`
	Env             map[string]string `json:"env"`
	Cwd             string            `json:"cwd"`
	Terminal        *bool             `json:"terminal"`
	NoNewPrivileges *bool             `json:"noNewPrivileges"`
}

func NewContainerDetails(
	process *ContainerDetailsProcess,
) *ContainerDetails {
	return &ContainerDetails{
		Process: process,
	}
}

func (d *ContainerDetails) IsDirty() bool {
	return false
}

type InstanceState string

const (
	InstanceStateUnknown InstanceState = "unknown"
	InstanceStateRunning InstanceState = "running"
	InstanceStateStopped InstanceState = "stopped"
)

type ReservationStatus string

const (
	ReservationStatusPending    ReservationStatus = "pending"
	ReservationStatusConfirmed  ReservationStatus = "confirmed"
	ReservationStatusDispatched ReservationStatus = "dispatched"
	ReservationStatusPlaced     ReservationStatus = "placed"
	ReservationStatusFailed     ReservationStatus = "failed"
)

type Instance struct {
	Base
	change.List[InstanceChange]

	kind InstanceKind

	name string

	desiredState InstanceState
	currentState InstanceState

	nodeId            uuid.UUID
	reservationStatus ReservationStatus
	reservationError  *string

	imageId *uuid.UUID

	nodePool        string
	arch            string
	schedulingGroup string

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	details InstanceDetails

	networkOrder []uuid.UUID

	serialNumber string
}

func NewInstance(
	id uuid.UUID,
	name string,
	desiredState InstanceState,
	nodeId uuid.UUID,
	imageId uuid.UUID,
	nodePool string,
	arch string,
	schedulingGroup string,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	networkOrder []uuid.UUID,
	details InstanceDetails,
	serialNumber string,
) *Instance {
	var kind InstanceKind

	switch details.(type) {
	case *VmDetails:
		kind = InstanceKindVm
	case *MicoVmDetails:
		kind = InstanceKindMicroVM
	case *ContainerDetails:
		kind = InstanceKindContainer
	default:
		logging.Logger.Panicf("unsupported instance details: %q", reflect.TypeOf(details).Name())
	}

	return &Instance{
		Base:              NewBaseWithId(id),
		List:              change.NewChanges[InstanceChange](),
		kind:              kind,
		name:              name,
		desiredState:      desiredState,
		currentState:      InstanceStateUnknown,
		nodeId:            nodeId,
		reservationStatus: ReservationStatusPending,
		imageId:           &imageId,
		nodePool:          nodePool,
		arch:              arch,
		schedulingGroup:   schedulingGroup,
		cpuCount:          cpuCount,
		ramBytes:          ramBytes,
		diskBytes:         diskBytes,
		readonlyDisk:      readonlyDisk,
		networkOrder:      networkOrder,
		details:           details,
		serialNumber:      serialNumber,
	}
}

func NewInstanceFromDb(
	name string,
	desiredState InstanceState,
	currentState InstanceState,
	nodeId uuid.UUID,
	reservationStatus ReservationStatus,
	reservationError *string,
	imageId *uuid.UUID,
	nodePool string,
	arch string,
	schedulingGroup string,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	networkOrder []uuid.UUID,
	details InstanceDetails,
	serialNumber string,
	base Base,
) *Instance {
	var kind InstanceKind

	switch details.(type) {
	case *VmDetails:
		kind = InstanceKindVm
	case *MicoVmDetails:
		kind = InstanceKindMicroVM
	case *ContainerDetails:
		kind = InstanceKindContainer
	default:
		logging.Logger.Panicf("unsupported instance details: %q", reflect.TypeOf(details).Name())
	}

	return &Instance{
		Base:              base,
		List:              change.NewChanges[InstanceChange](),
		kind:              kind,
		name:              name,
		desiredState:      desiredState,
		currentState:      currentState,
		nodeId:            nodeId,
		reservationStatus: reservationStatus,
		reservationError:  reservationError,
		imageId:           imageId,
		nodePool:          nodePool,
		arch:              arch,
		schedulingGroup:   schedulingGroup,
		cpuCount:          cpuCount,
		ramBytes:          ramBytes,
		diskBytes:         diskBytes,
		readonlyDisk:      readonlyDisk,
		networkOrder:      networkOrder,
		details:           details,
		serialNumber:      serialNumber,
	}
}

func (i *Instance) GetName() string {
	return i.name
}

func (i *Instance) GetSerialNumber() string {
	return i.serialNumber
}

func (i *Instance) GetDesiredState() InstanceState {
	return i.desiredState
}

func (i *Instance) SetDesiredState(desiredState InstanceState) {
	if desiredState == i.desiredState {
		return
	}

	i.desiredState = desiredState
	i.TrackChange(InstanceDesiredStateChange)
}

func (i *Instance) GetCurrentState() InstanceState {
	return i.currentState
}

func (i *Instance) SetCurrentState(currentState InstanceState) {
	if currentState == i.currentState {
		return
	}

	i.currentState = currentState
	i.TrackChange(InstanceCurrentStateChange)
}

func (i *Instance) GetNodeId() uuid.UUID {
	return i.nodeId
}

func (i *Instance) GetReservationStatus() ReservationStatus {
	return i.reservationStatus
}

func (i *Instance) SetReservationStatus(reservationStatus ReservationStatus) {
	if reservationStatus == i.reservationStatus {
		return
	}

	i.reservationStatus = reservationStatus
	i.TrackChange(InstanceReservationStatusChange)
}

func (i *Instance) GetReservationError() *string {
	return i.reservationError
}

func (i *Instance) SetReservationError(reservationError *string) {
	i.reservationError = reservationError
	i.TrackChange(InstanceReservationErrorChange)
}

func (i *Instance) GetImageId() *uuid.UUID {
	return i.imageId
}

func (i *Instance) GetNodePool() string {
	return i.nodePool
}

func (i *Instance) GetArch() string {
	return i.arch
}

func (i *Instance) GetSchedulingGroup() string {
	return i.schedulingGroup
}

func (i *Instance) GetCpuCount() uint32 {
	return i.cpuCount
}

func (i *Instance) GetRamBytes() uint64 {
	return i.ramBytes
}

func (i *Instance) GetDiskBytes() uint64 {
	return i.diskBytes
}

func (i *Instance) GetReadonlyDisk() bool {
	return i.readonlyDisk
}

func (i *Instance) GetNetworkOrder() []uuid.UUID {
	return i.networkOrder
}

func (i *Instance) GetKind() InstanceKind {
	return i.kind
}

func (i *Instance) GetDetails() InstanceDetails {
	return i.details
}

type InstanceFilter struct {
	id                *uuid.UUID
	name              *string
	nodeId            *uuid.UUID
	reservationStatus *ReservationStatus
}

func NewInstanceFilter() *InstanceFilter {
	return &InstanceFilter{}
}

func (f *InstanceFilter) Clone() *InstanceFilter {
	clone := *f
	return &clone
}

func (f *InstanceFilter) WithId(id uuid.UUID) *InstanceFilter {
	result := f.Clone()
	result.id = &id

	return result
}

func (f *InstanceFilter) HasId() bool {
	return f.id != nil
}

func (f *InstanceFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *InstanceFilter) WithName(name string) *InstanceFilter {
	result := f.Clone()
	result.name = &name

	return result
}

func (f *InstanceFilter) HasName() bool {
	return f.name != nil
}

func (f *InstanceFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

func (f *InstanceFilter) WithNodeId(nodeId uuid.UUID) *InstanceFilter {
	result := f.Clone()
	result.nodeId = &nodeId

	return result
}

func (f *InstanceFilter) HasNodeId() bool {
	return f.nodeId != nil
}

func (f *InstanceFilter) GetNodeId() uuid.UUID {
	return pointer.DerefOrZero(f.nodeId)
}

func (f *InstanceFilter) WithReservationStatus(reservationStatus ReservationStatus) *InstanceFilter {
	result := f.Clone()
	result.reservationStatus = &reservationStatus

	return result
}

func (f *InstanceFilter) HasReservationStatus() bool {
	return f.reservationStatus != nil
}

func (f *InstanceFilter) GetReservationStatus() ReservationStatus {
	return pointer.DerefOrZero(f.reservationStatus)
}

var ErrInstanceNotFound = errors.New("instance not found")

type InstanceRepository interface {
	Any(ctx context.Context, filter *InstanceFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *InstanceFilter) (*Instance, error)
	First(ctx context.Context, filter *InstanceFilter) (*Instance, error)
	List(ctx context.Context, filter *InstanceFilter) ([]*Instance, error)
	Insert(instance *Instance)
	Update(instance *Instance)
	Delete(instance *Instance)
}
