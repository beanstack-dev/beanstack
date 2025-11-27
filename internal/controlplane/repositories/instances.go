package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Instance struct {
	Base
	nodeId uuid.UUID
}

func NewInstance(nodeId uuid.UUID) Instance {
	return Instance{
		Base:   NewBase(),
		nodeId: nodeId,
	}
}

func (i *Instance) GetNodeId() uuid.UUID {
	return i.nodeId
}

type InstanceFilter struct {
	id     *uuid.UUID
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
	First(ctx context.Context, filter *InstanceFilter) (*Instance, error)
}
