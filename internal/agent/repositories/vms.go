package repositories

import (
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type VMChange int

const (
	VMStateChange VMChange = iota
	VMPlacementStatusChange
)

type VMPlacementStatus string

const (
	VMPlacementStatusPending VMPlacementStatus = "pending"
	VMPlacementStatusPlaced  VMPlacementStatus = "placed"
	VMPlacementStatusFailed  VMPlacementStatus = "failed"
)

type VM struct {
	Base
	change.List[VMChange]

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

	state types.VMState

	placementStatus VMPlacementStatus
	placementError  *string

	serialNumber string
}

func NewVM(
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
	state types.VMState,
	serialNumber string,
) *VM {
	return &VM{
		Base:                   NewBaseWithID(id),
		List:                   change.NewChanges[VMChange](),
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
		placementStatus:        VMPlacementStatusPending,
		serialNumber:           serialNumber,
	}
}

func NewVMFromDB(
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
	state types.VMState,
	placementStatus VMPlacementStatus,
	placementError *string,
	serialNumber string,
	base Base,
) *VM {
	return &VM{
		Base:                   base,
		List:                   change.NewChanges[VMChange](),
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

func (v *VM) GetCPUCount() uint32 {
	return v.cpuCount
}

func (v *VM) GetSerialNumber() string {
	return v.serialNumber
}

func (v *VM) GetRAMBytes() uint64 {
	return v.ramBytes
}

func (v *VM) GetDiskBytes() uint64 {
	return v.diskBytes
}

func (v *VM) GetReadonlyDisk() bool {
	return v.readonlyDisk
}

func (v *VM) GetImage() string {
	return v.image
}

func (v *VM) GetNetworkOrder() []uuid.UUID {
	return v.networkOrder
}

func (v *VM) GetCloudInitMetaData() string {
	return v.cloudInitMetaData
}

func (v *VM) GetCloudInitVendorData() string {
	return v.cloudInitVendorData
}

func (v *VM) GetCloudInitUserData() string {
	return v.cloudInitUserData
}

func (v *VM) GetCloudInitNetworkConfig() string {
	return v.cloudInitNetworkConfig
}

func (v *VM) GetState() types.VMState {
	return v.state
}

func (v *VM) SetState(state types.VMState) {
	if state == v.state {
		return
	}

	v.state = state
	v.TrackChange(VMStateChange)
}

func (v *VM) GetPlacementStatus() VMPlacementStatus {
	return v.placementStatus
}

func (v *VM) GetPlacementError() *string {
	return v.placementError
}

func (v *VM) SetPlacementStatus(status VMPlacementStatus, placementError *string) {
	v.placementStatus = status
	v.placementError = placementError
	v.TrackChange(VMPlacementStatusChange)
}

type VMFilter struct {
	id *uuid.UUID
}

func NewVMFilter() *VMFilter {
	return &VMFilter{}
}

func (f *VMFilter) clone() *VMFilter {
	clone := *f
	return &clone
}

func (f *VMFilter) WithID(id uuid.UUID) *VMFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *VMFilter) HasID() bool {
	return f.id != nil
}

func (f *VMFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrVMNotFound = errors.New("vm not found")

type VMRepository interface {
	Any(ctx context.Context, filter *VMFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VMFilter) (*VM, error)
	First(ctx context.Context, filter *VMFilter) (*VM, error)
	Find(ctx context.Context, id uuid.UUID) (*VM, error)
	List(ctx context.Context, filter *VMFilter) ([]*VM, error)
	Insert(vm *VM)
	Update(vm *VM)
	Delete(vm *VM)
}
