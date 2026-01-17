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
)

type Vm struct {
	Base
	change.List[VmChange]

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	imageUrl  string
	imageHash string

	networkOrder []uuid.UUID

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	state types.InstanceState
}

func NewVm(
	id uuid.UUID,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	state types.InstanceState,
) *Vm {
	return &Vm{
		Base:                   NewBaseWithId(id),
		List:                   change.NewChanges[VmChange](),
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
		imageUrl:               imageUrl,
		imageHash:              imageHash,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
		state:                  state,
	}
}

func NewVmFromDB(
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	cloudInitMetaData string,
	cloudInitVendorData string,
	cloudInitUserData string,
	cloudInitNetworkConfig string,
	state types.InstanceState,
	base Base,
) *Vm {
	return &Vm{
		Base:                   base,
		List:                   change.NewChanges[VmChange](),
		cpuCount:               cpuCount,
		ramBytes:               ramBytes,
		diskBytes:              diskBytes,
		imageUrl:               imageUrl,
		imageHash:              imageHash,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
		state:                  state,
	}
}

func (i *Vm) GetCpuCount() uint32 {
	return i.cpuCount
}

func (i *Vm) GetRamBytes() uint64 {
	return i.ramBytes
}

func (i *Vm) GetDiskBytes() uint64 {
	return i.diskBytes
}

func (i *Vm) GetImageUrl() string {
	return i.imageUrl
}

func (i *Vm) GetImageHash() string {
	return i.imageHash
}

func (i *Vm) GetNetworkOrder() []uuid.UUID {
	return i.networkOrder
}

func (i *Vm) GetCloudInitMetaData() string {
	return i.cloudInitMetaData
}

func (i *Vm) GetCloudInitVendorData() string {
	return i.cloudInitVendorData
}

func (i *Vm) GetCloudInitUserData() string {
	return i.cloudInitUserData
}

func (i *Vm) GetCloudInitNetworkConfig() string {
	return i.cloudInitNetworkConfig
}

func (i *Vm) GetState() types.InstanceState {
	return i.state
}

func (i *Vm) SetState(state types.InstanceState) {
	if state == i.state {
		return
	}

	i.state = state
	i.TrackChange(VmStateChange)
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
}
