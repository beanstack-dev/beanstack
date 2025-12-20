package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type InstanceState string

const (
	InstanceStateRunning  InstanceState = "running"
	InstanceStateStopped  InstanceState = "stopped"
	InstanceStateDeleted  InstanceState = "deleted"
	InstanceStateRebooted InstanceState = "rebooted"
)

type InstanceChange int

const (
	InstanceStateChange InstanceChange = iota
)

type Instance struct {
	Base
	change.List[InstanceChange]

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	imageUrl  string
	imageHash string

	networkOrder []uuid.UUID

	state InstanceState
}

func NewInstance(
	id uuid.UUID,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	state InstanceState,
) *Instance {
	return &Instance{
		Base:         NewBaseWithId(id),
		List:         change.NewChanges[InstanceChange](),
		cpuCount:     cpuCount,
		ramBytes:     ramBytes,
		diskBytes:    diskBytes,
		imageUrl:     imageUrl,
		imageHash:    imageHash,
		networkOrder: networkOrder,
		state:        state,
	}
}

func NewInstanceFromDB(
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	imageUrl string,
	imageHash string,
	networkOrder []uuid.UUID,
	state InstanceState,
	base Base,
) *Instance {
	return &Instance{
		Base:         base,
		List:         change.NewChanges[InstanceChange](),
		cpuCount:     cpuCount,
		ramBytes:     ramBytes,
		diskBytes:    diskBytes,
		imageUrl:     imageUrl,
		imageHash:    imageHash,
		networkOrder: networkOrder,
		state:        state,
	}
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

func (i *Instance) GetImageUrl() string {
	return i.imageUrl
}

func (i *Instance) GetImageHash() string {
	return i.imageHash
}

func (i *Instance) GetNetworkOrder() []uuid.UUID {
	return i.networkOrder
}

func (i *Instance) GetState() InstanceState {
	return i.state
}

func (i *Instance) SetState(state InstanceState) {
	if state == i.state {
		return
	}

	i.state = state
	i.TrackChange(InstanceStateChange)
}

type InstanceFilter struct {
	id *uuid.UUID
}

func NewInstanceFilter() *InstanceFilter {
	return &InstanceFilter{}
}

func (f *InstanceFilter) clone() *InstanceFilter {
	clone := *f
	return &clone
}

func (f *InstanceFilter) WithId(id uuid.UUID) *InstanceFilter {
	result := f.clone()
	result.id = &id
	return result
}

func (f *InstanceFilter) HasId() bool {
	return f.id != nil
}

func (f *InstanceFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

var ErrInstanceNotFound = errors.New("instance not found")

type InstanceRepository interface {
	Any(ctx context.Context, filter *InstanceFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *InstanceFilter) (*Instance, error)
	First(ctx context.Context, filter *InstanceFilter) (*Instance, error)
	Find(ctx context.Context, id uuid.UUID) (*Instance, error)
	Insert(ctx context.Context, instance *Instance) error
	Update(ctx context.Context, instance *Instance) error
}
