package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type InstanceChange int

const (
	InstanceReservationStatusChange InstanceChange = iota
)

type Instance struct {
	Base
	change.List[InstanceChange]

	name string

	nodeId            uuid.UUID
	reservationStatus string

	imageUrl  string
	imageHash string

	nodePool        string
	arch            string
	schedulingGroup string

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	networkOrder []uuid.UUID
}

func NewInstance(
	id uuid.UUID,
	name string,
	nodeId uuid.UUID,
	imageUrl string,
	imageHash string,
	nodePool string,
	arch string,
	schedulingGroup string,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	networkOrder []uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
) *Instance {
	return &Instance{
		Base:                   NewBaseWithId(id),
		List:                   change.NewChanges[InstanceChange](),
		name:                   name,
		nodeId:                 nodeId,
		reservationStatus:      "pending",
		imageUrl:               imageUrl,
		imageHash:              imageHash,
		nodePool:               nodePool,
		arch:                   arch,
		schedulingGroup:        schedulingGroup,
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
		readonlyDisk:           readonlyDisk,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
	}
}

func NewInstanceFromDb(
	name string,
	nodeId uuid.UUID,
	reservationStatus string,
	imageUrl string,
	imageHash string,
	nodePool string,
	arch string,
	schedulingGroup string,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	networkOrder []uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	base Base,
) *Instance {
	return &Instance{
		Base:                   base,
		List:                   change.NewChanges[InstanceChange](),
		name:                   name,
		nodeId:                 nodeId,
		reservationStatus:      reservationStatus,
		imageUrl:               imageUrl,
		imageHash:              imageHash,
		nodePool:               nodePool,
		arch:                   arch,
		schedulingGroup:        schedulingGroup,
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
		readonlyDisk:           readonlyDisk,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
	}
}

func (i *Instance) GetName() string {
	return i.name
}

func (i *Instance) GetNodeId() uuid.UUID {
	return i.nodeId
}

func (i *Instance) GetReservationStatus() string {
	return i.reservationStatus
}

func (i *Instance) SetReservationStatus(reservationStatus string) {
	if reservationStatus == i.reservationStatus {
		return
	}

	i.reservationStatus = reservationStatus
	i.TrackChange(InstanceReservationStatusChange)
}

func (i *Instance) GetImageUrl() string {
	return i.imageUrl
}

func (i *Instance) GetImageHash() string {
	return i.imageHash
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

func (i *Instance) GetCloudInitMetaData() string {
	return i.cloudInitMetaData
}

func (i *Instance) GetCloudInitVendorData() string {
	return i.cloudInitVendorData
}

func (i *Instance) GetCloudInitUserData() string {
	return i.cloudInitUserData
}

func (i *Instance) GetCloudInitNetworkConfig() string {
	return i.cloudInitNetworkConfig
}

type InstanceFilter struct {
	id     *uuid.UUID
	name   *string
	nodeId *uuid.UUID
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
