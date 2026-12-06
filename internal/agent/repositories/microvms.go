package repositories

import (
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type InitMode string

const (
	InitModeImage     InitMode = "image"
	InitModeBeanstack InitMode = "beanstack"
)

type MicroVMChange int

const (
	MicroVMStateChange MicroVMChange = iota
	MicroVMPlacementStatusChange
)

type MicroVMPlacementStatus string

const (
	MicroVMPlacementStatusPending MicroVMPlacementStatus = "pending"
	MicroVMPlacementStatusPlaced  MicroVMPlacementStatus = "placed"
	MicroVMPlacementStatusFailed  MicroVMPlacementStatus = "failed"
)

type MicroVM struct {
	Base
	change.List[MicroVMChange]

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	image string

	networkOrder []uuid.UUID

	kernel string

	initMode InitMode

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	imageMetadata string

	state types.MicroVMState

	placementStatus MicroVMPlacementStatus
	placementError  *string

	serialNumber string
}

func NewMicroVM(
	id uuid.UUID,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	image string,
	networkOrder []uuid.UUID,
	kernel string,
	initMode InitMode,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	imageMetadata string,
	state types.MicroVMState,
	serialNumber string,
) *MicroVM {
	return &MicroVM{
		Base:         NewBaseWithID(id),
		List:         change.NewChanges[MicroVMChange](),
		cpuCount:     cpuCount,
		ramBytes:     ramBytes,
		diskBytes:    diskBytes,
		readonlyDisk: readonlyDisk,
		image:        image,
		networkOrder: networkOrder,
		kernel:       kernel,
		initMode:     initMode,

		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,

		imageMetadata: imageMetadata,

		state:           state,
		placementStatus: MicroVMPlacementStatusPending,
		serialNumber:    serialNumber,
	}
}

func NewMicroVMFromDB(
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	image string,
	networkOrder []uuid.UUID,
	kernel string,
	initMode InitMode,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	imageMetadata string,
	state types.MicroVMState,
	placementStatus MicroVMPlacementStatus,
	placementError *string,
	serialNumber string,
	base Base,
) *MicroVM {
	return &MicroVM{
		Base:         base,
		List:         change.NewChanges[MicroVMChange](),
		cpuCount:     cpuCount,
		ramBytes:     ramBytes,
		diskBytes:    diskBytes,
		readonlyDisk: readonlyDisk,
		image:        image,
		networkOrder: networkOrder,
		kernel:       kernel,
		initMode:     initMode,

		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,

		imageMetadata: imageMetadata,

		state:           state,
		placementStatus: placementStatus,
		placementError:  placementError,
		serialNumber:    serialNumber,
	}
}

func (v *MicroVM) GetCPUCount() uint32 {
	return v.cpuCount
}

func (v *MicroVM) GetSerialNumber() string {
	return v.serialNumber
}

func (v *MicroVM) GetRAMBytes() uint64 {
	return v.ramBytes
}

func (v *MicroVM) GetDiskBytes() uint64 {
	return v.diskBytes
}

func (v *MicroVM) GetReadonlyDisk() bool {
	return v.readonlyDisk
}

func (v *MicroVM) GetImage() string {
	return v.image
}

func (v *MicroVM) GetNetworkOrder() []uuid.UUID {
	return v.networkOrder
}

func (v *MicroVM) GetKernel() string {
	return v.kernel
}

func (v *MicroVM) GetInitMode() InitMode {
	return v.initMode
}

func (v *MicroVM) GetCloudInitMetaData() string {
	return v.cloudInitMetaData
}

func (v *MicroVM) GetCloudInitVendorData() string {
	return v.cloudInitVendorData
}

func (v *MicroVM) GetCloudInitUserData() string {
	return v.cloudInitUserData
}

func (v *MicroVM) GetCloudInitNetworkConfig() string {
	return v.cloudInitNetworkConfig
}

func (v *MicroVM) GetImageMetadata() string {
	return v.imageMetadata
}

func (v *MicroVM) GetState() types.MicroVMState {
	return v.state
}

func (v *MicroVM) SetState(state types.MicroVMState) {
	if state == v.state {
		return
	}

	v.state = state
	v.TrackChange(MicroVMStateChange)
}

func (v *MicroVM) GetPlacementStatus() MicroVMPlacementStatus {
	return v.placementStatus
}

func (v *MicroVM) GetPlacementError() *string {
	return v.placementError
}

func (v *MicroVM) SetPlacementStatus(status MicroVMPlacementStatus, placementError *string) {
	v.placementStatus = status
	v.placementError = placementError
	v.TrackChange(MicroVMPlacementStatusChange)
}

type MicroVMFilter struct {
	id *uuid.UUID
}

func NewMicroVMFilter() *MicroVMFilter {
	return &MicroVMFilter{}
}

func (f *MicroVMFilter) clone() *MicroVMFilter {
	clone := *f
	return &clone
}

func (f *MicroVMFilter) WithID(id uuid.UUID) *MicroVMFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *MicroVMFilter) HasID() bool {
	return f.id != nil
}

func (f *MicroVMFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrMicroVMNotFound = errors.New("microvm not found")

type MicroVMRepository interface {
	Any(ctx context.Context, filter *MicroVMFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *MicroVMFilter) (*MicroVM, error)
	First(ctx context.Context, filter *MicroVMFilter) (*MicroVM, error)
	Find(ctx context.Context, id uuid.UUID) (*MicroVM, error)
	List(ctx context.Context, filter *MicroVMFilter) ([]*MicroVM, error)
	Insert(microVM *MicroVM)
	Update(microVM *MicroVM)
	Delete(microVM *MicroVM)
}
