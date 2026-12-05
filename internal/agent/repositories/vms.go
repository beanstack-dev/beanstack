package repositories

import (
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type VmChange int

const (
	VmStateChange VmChange = iota
	VmPlacementStatusChange
)

type VmPlacementStatus string

const (
	VmPlacementStatusPending VmPlacementStatus = "pending"
	VmPlacementStatusPlaced  VmPlacementStatus = "placed"
	VmPlacementStatusFailed  VmPlacementStatus = "failed"
)

type Vm struct {
	Base
	change.List[VmChange]

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	image string

	networkOrder []uuid.UUID

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	state types.VmState

	placementStatus VmPlacementStatus
	placementError  *string

	serialNumber string
}

func NewVm(
	id uuid.UUID,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	image string,
	networkOrder []uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	state types.VmState,
	serialNumber string,
) *Vm {
	return &Vm{
		Base:                   NewBaseWithId(id),
		List:                   change.NewChanges[VmChange](),
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
		readonlyDisk:           readonlyDisk,
		image:                  image,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
		state:                  state,
		placementStatus:        VmPlacementStatusPending,
		serialNumber:           serialNumber,
	}
}

func NewVmFromDB(
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	image string,
	networkOrder []uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	state types.VmState,
	placementStatus VmPlacementStatus,
	placementError *string,
	serialNumber string,
	base Base,
) *Vm {
	return &Vm{
		Base:                   base,
		List:                   change.NewChanges[VmChange](),
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
		readonlyDisk:           readonlyDisk,
		image:                  image,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
		state:                  state,
		placementStatus:        placementStatus,
		placementError:         placementError,
		serialNumber:           serialNumber,
	}
}

func (v *Vm) GetCpuCount() uint32 {
	return v.cpuCount
}

func (v *Vm) GetSerialNumber() string {
	return v.serialNumber
}

func (v *Vm) GetRamBytes() uint64 {
	return v.ramBytes
}

func (v *Vm) GetDiskBytes() uint64 {
	return v.diskBytes
}

func (v *Vm) GetReadonlyDisk() bool {
	return v.readonlyDisk
}

func (v *Vm) GetImage() string {
	return v.image
}

func (v *Vm) GetNetworkOrder() []uuid.UUID {
	return v.networkOrder
}

func (v *Vm) GetCloudInitMetaData() string {
	return v.cloudInitMetaData
}

func (v *Vm) GetCloudInitVendorData() string {
	return v.cloudInitVendorData
}

func (v *Vm) GetCloudInitUserData() string {
	return v.cloudInitUserData
}

func (v *Vm) GetCloudInitNetworkConfig() string {
	return v.cloudInitNetworkConfig
}

func (v *Vm) GetState() types.VmState {
	return v.state
}

func (v *Vm) SetState(state types.VmState) {
	if state == v.state {
		return
	}

	v.state = state
	v.TrackChange(VmStateChange)
}

func (v *Vm) GetPlacementStatus() VmPlacementStatus {
	return v.placementStatus
}

func (v *Vm) GetPlacementError() *string {
	return v.placementError
}

func (v *Vm) SetPlacementStatus(status VmPlacementStatus, placementError *string) {
	v.placementStatus = status
	v.placementError = placementError
	v.TrackChange(VmPlacementStatusChange)
}

type VmFilter struct {
	id *uuid.UUID
}

func NewVmFilter() *VmFilter {
	return &VmFilter{}
}

func (f *VmFilter) clone() *VmFilter {
	clone := *f
	return &clone
}

func (f *VmFilter) WithId(id uuid.UUID) *VmFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *VmFilter) HasId() bool {
	return f.id != nil
}

func (f *VmFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrVmNotFound = errors.New("vm not found")

type VmRepository interface {
	Any(ctx context.Context, filter *VmFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VmFilter) (*Vm, error)
	First(ctx context.Context, filter *VmFilter) (*Vm, error)
	Find(ctx context.Context, id uuid.UUID) (*Vm, error)
	List(ctx context.Context, filter *VmFilter) ([]*Vm, error)
	Insert(vm *Vm)
	Update(vm *Vm)
	Delete(vm *Vm)
}
