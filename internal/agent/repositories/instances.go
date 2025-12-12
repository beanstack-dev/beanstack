package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Instance struct {
	Base

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64
}

func NewInstance(
	id uuid.UUID,
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
) *Instance {
	return &Instance{
		Base:      NewBase(),
		cpuCount:  cpuCount,
		ramBytes:  ramBytes,
		diskBytes: diskBytes,
	}
}

func NewInstanceFromDB(
	cpuCount uint32,
	ramBytes uint64,
	diskBytes uint64,
	base Base,
) *Instance {
	return &Instance{
		Base:      base,
		cpuCount:  cpuCount,
		ramBytes:  ramBytes,
		diskBytes: diskBytes,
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
	Insert(ctx context.Context, instance *Instance) error
}
