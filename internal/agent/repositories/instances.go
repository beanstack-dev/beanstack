package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Instance struct {
	Base
	controlPlaneId uuid.UUID
}

func NewInstance(controlPlaneId uuid.UUID) Instance {
	return Instance{
		Base:           NewBase(),
		controlPlaneId: controlPlaneId,
	}
}

func NewInstanceFromDB(controlPlaneId uuid.UUID, base Base) *Instance {
	return &Instance{
		Base:           base,
		controlPlaneId: controlPlaneId,
	}
}

func (i *Instance) GetControlPlaneId() uuid.UUID {
	return i.controlPlaneId
}

type InstanceFilter struct {
	id             *uuid.UUID
	controlPlaneId *uuid.UUID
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

func (f *InstanceFilter) WithControlPlaneId(id uuid.UUID) *InstanceFilter {
	result := f.clone()
	result.controlPlaneId = &id
	return result
}

func (f *InstanceFilter) HasControlPlaneId() bool {
	return f.controlPlaneId != nil
}

func (f *InstanceFilter) GetControlPlaneId() uuid.UUID {
	return pointer.DerefOrZero(f.controlPlaneId)
}

var ErrInstanceNotFound = errors.New("instance not found")

type InstanceRepository interface {
	First(ctx context.Context, filter *InstanceFilter) (*Instance, error)
}
