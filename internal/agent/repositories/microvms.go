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

type MicroVmChange int

const (
	MicroVmStateChange MicroVmChange = iota
	MicroVmPlacementStatusChange
)

type MicroVmPlacementStatus string

const (
	MicroVmPlacementStatusPending MicroVmPlacementStatus = "pending"
	MicroVmPlacementStatusPlaced  MicroVmPlacementStatus = "placed"
	MicroVmPlacementStatusFailed  MicroVmPlacementStatus = "failed"
)

type MicroVm struct {
	Base
	change.List[MicroVmChange]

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

	state types.MicroVmState

	placementStatus MicroVmPlacementStatus
	placementError  *string

	serialNumber string
}

func NewMicroVm(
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
	state types.MicroVmState,
	serialNumber string,
) *MicroVm {
	return &MicroVm{
		Base:         NewBaseWithId(id),
		List:         change.NewChanges[MicroVmChange](),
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
		placementStatus: MicroVmPlacementStatusPending,
		serialNumber:    serialNumber,
	}
}

func NewMicroVmFromDB(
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
	state types.MicroVmState,
	placementStatus MicroVmPlacementStatus,
	placementError *string,
	serialNumber string,
	base Base,
) *MicroVm {
	return &MicroVm{
		Base:         base,
		List:         change.NewChanges[MicroVmChange](),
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

func (v *MicroVm) GetCpuCount() uint32 {
	return v.cpuCount
}

func (v *MicroVm) GetSerialNumber() string {
	return v.serialNumber
}

func (v *MicroVm) GetRamBytes() uint64 {
	return v.ramBytes
}

func (v *MicroVm) GetDiskBytes() uint64 {
	return v.diskBytes
}

func (v *MicroVm) GetReadonlyDisk() bool {
	return v.readonlyDisk
}

func (v *MicroVm) GetImage() string {
	return v.image
}

func (v *MicroVm) GetNetworkOrder() []uuid.UUID {
	return v.networkOrder
}

func (v *MicroVm) GetKernel() string {
	return v.kernel
}

func (v *MicroVm) GetInitMode() InitMode {
	return v.initMode
}

func (v *MicroVm) GetCloudInitMetaData() string {
	return v.cloudInitMetaData
}

func (v *MicroVm) GetCloudInitVendorData() string {
	return v.cloudInitVendorData
}

func (v *MicroVm) GetCloudInitUserData() string {
	return v.cloudInitUserData
}

func (v *MicroVm) GetCloudInitNetworkConfig() string {
	return v.cloudInitNetworkConfig
}

func (v *MicroVm) GetImageMetadata() string {
	return v.imageMetadata
}

func (v *MicroVm) GetState() types.MicroVmState {
	return v.state
}

func (v *MicroVm) SetState(state types.MicroVmState) {
	if state == v.state {
		return
	}

	v.state = state
	v.TrackChange(MicroVmStateChange)
}

func (v *MicroVm) GetPlacementStatus() MicroVmPlacementStatus {
	return v.placementStatus
}

func (v *MicroVm) GetPlacementError() *string {
	return v.placementError
}

func (v *MicroVm) SetPlacementStatus(status MicroVmPlacementStatus, placementError *string) {
	v.placementStatus = status
	v.placementError = placementError
	v.TrackChange(MicroVmPlacementStatusChange)
}

type MicroVmFilter struct {
	id *uuid.UUID
}

func NewMicroVmFilter() *MicroVmFilter {
	return &MicroVmFilter{}
}

func (f *MicroVmFilter) clone() *MicroVmFilter {
	clone := *f
	return &clone
}

func (f *MicroVmFilter) WithId(id uuid.UUID) *MicroVmFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *MicroVmFilter) HasId() bool {
	return f.id != nil
}

func (f *MicroVmFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrMicroVmNotFound = errors.New("microvm not found")

type MicroVmRepository interface {
	Any(ctx context.Context, filter *MicroVmFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *MicroVmFilter) (*MicroVm, error)
	First(ctx context.Context, filter *MicroVmFilter) (*MicroVm, error)
	Find(ctx context.Context, id uuid.UUID) (*MicroVm, error)
	List(ctx context.Context, filter *MicroVmFilter) ([]*MicroVm, error)
	Insert(microVm *MicroVm)
	Update(microVm *MicroVm)
	Delete(microVm *MicroVm)
}
