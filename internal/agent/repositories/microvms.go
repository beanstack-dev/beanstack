package repositories

import (
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type MicroVmChange int

const (
	MicroVmStateChange MicroVmChange = iota
)

type MicroVm struct {
	Base
	change.List[MicroVmChange]

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	imageUrl  string
	imageHash string

	networkOrder []uuid.UUID

	kernel string

	state types.MicroVmState
}

func NewMicroVm(
	id uuid.UUID,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	kernel string,
	state types.MicroVmState,
) *MicroVm {
	return &MicroVm{
		Base:         NewBaseWithId(id),
		List:         change.NewChanges[MicroVmChange](),
		cpuCount:     cpuCount,
		ramBytes:     ramBytes,
		diskBytes:    diskBytes,
		readonlyDisk: readonlyDisk,
		imageUrl:     imageUrl,
		imageHash:    imageHash,
		networkOrder: networkOrder,
		kernel:       kernel,
		state:        state,
	}
}

func NewMicroVmFromDB(
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	readonlyDisk bool,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	kernel string,
	state types.MicroVmState,
	base Base,
) *MicroVm {
	return &MicroVm{
		Base:         base,
		List:         change.NewChanges[MicroVmChange](),
		cpuCount:     cpuCount,
		ramBytes:     ramBytes,
		diskBytes:    diskBytes,
		readonlyDisk: readonlyDisk,
		imageUrl:     imageUrl,
		imageHash:    imageHash,
		networkOrder: networkOrder,
		kernel:       kernel,
		state:        state,
	}
}

func (v *MicroVm) GetCpuCount() uint32 {
	return v.cpuCount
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

func (v *MicroVm) GetImageUrl() string {
	return v.imageUrl
}

func (v *MicroVm) GetImageHash() string {
	return v.imageHash
}

func (v *MicroVm) GetNetworkOrder() []uuid.UUID {
	return v.networkOrder
}

func (v *MicroVm) GetKernel() string {
	return v.kernel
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
}
