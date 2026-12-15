package models

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"errors"
	"reflect"

	"github.com/google/uuid"
)

type InstanceKind string

const (
	InstanceKindVM        InstanceKind = "vm"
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

type VMDetails struct {
	CloudInitMetaData      string `json:"cloudInitMetaData"`
	CloudInitVendorData    string `json:"cloudInitVendorData"`
	CloudInitUserData      string `json:"cloudInitUserData"`
	CloudInitNetworkConfig string `json:"cloudInitNetworkConfig"`
}

func NewVMDetails(
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
) *VMDetails {
	return &VMDetails{
		CloudInitMetaData:      cloudInitMetaData,
		CloudInitVendorData:    cloudInitVendorData,
		CloudInitUserData:      cloudInitUserData,
		CloudInitNetworkConfig: cloudInitNetworkConfig,
	}
}

func (d *VMDetails) IsDirty() bool {
	return false
}

type MicroVMDetails struct {
	KernelImageID          uuid.UUID `json:"kernelImageId"`
	CloudInitMetaData      string    `json:"cloudInitMetaData"`
	CloudInitVendorData    string    `json:"cloudInitVendorData"`
	CloudInitUserData      string    `json:"cloudInitUserData"`
	CloudInitNetworkConfig string    `json:"cloudInitNetworkConfig"`
}

func NewMicroVMDetails(
	kernelImageID uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
) *MicroVMDetails {
	return &MicroVMDetails{
		KernelImageID:          kernelImageID,
		CloudInitMetaData:      cloudInitMetaData,
		CloudInitVendorData:    cloudInitVendorData,
		CloudInitUserData:      cloudInitUserData,
		CloudInitNetworkConfig: cloudInitNetworkConfig,
	}
}

func (d *MicroVMDetails) IsDirty() bool {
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

	nodeID            uuid.UUID
	reservationStatus ReservationStatus
	reservationError  *string

	imageID *uuid.UUID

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
	nodeID uuid.UUID,
	imageID uuid.UUID,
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
	case *VMDetails:
		kind = InstanceKindVM
	case *MicroVMDetails:
		kind = InstanceKindMicroVM
	case *ContainerDetails:
		kind = InstanceKindContainer
	default:
		logging.Logger.Panicf("unsupported instance details: %q", reflect.TypeOf(details).Name())
	}

	return &Instance{
		Base:              NewBaseWithID(id),
		List:              change.NewChanges[InstanceChange](),
		kind:              kind,
		name:              name,
		desiredState:      desiredState,
		currentState:      InstanceStateUnknown,
		nodeID:            nodeID,
		reservationStatus: ReservationStatusPending,
		imageID:           &imageID,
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
	nodeID uuid.UUID,
	reservationStatus ReservationStatus,
	reservationError *string,
	imageID *uuid.UUID,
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
	case *VMDetails:
		kind = InstanceKindVM
	case *MicroVMDetails:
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
		nodeID:            nodeID,
		reservationStatus: reservationStatus,
		reservationError:  reservationError,
		imageID:           imageID,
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

func (i *Instance) GetNodeID() uuid.UUID {
	return i.nodeID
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

func (i *Instance) GetImageID() *uuid.UUID {
	return i.imageID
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

func (i *Instance) GetCPUCount() uint32 {
	return i.cpuCount
}

func (i *Instance) GetRAMBytes() uint64 {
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

var ErrInstanceNotFound = errors.New("instance not found")

var ErrInstanceNameTaken = errors.New("an instance with this name already exists")

var (
	ErrInstanceNotPlaced              = errors.New("instance is not placed yet, wait for its creation to finish")
	ErrRequestingInstanceNotOnNetwork = errors.New("the requesting instance is not on a network with this name")
	ErrInstanceNameNotResolved        = errors.New("no instance with this name")
)

var ErrInstanceInUse = errors.New("instance is still in use")

var ErrConflictingNodePins = errors.New("the instance's networks and volumes are pinned to different nodes")

var ErrNetworkListedTwice = errors.New("the instance lists the same network more than once")

var ErrInstanceNotStopped = errors.New("instance is not stopped, stop it first or delete it with force")
