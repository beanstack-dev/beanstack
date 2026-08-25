package repositories

import (
	"beanstack/internal/utils/change"
	"context"

	"github.com/google/uuid"
)

type ContainerUidRangeChange int

const (
	ContainerUidRangeContainerIdChange ContainerUidRangeChange = iota
)

type ContainerUidRange struct {
	Base
	change.List[ContainerUidRangeChange]

	block uint32

	containerId *uuid.UUID
}

func NewContainerUidRange(block uint32) *ContainerUidRange {
	return &ContainerUidRange{
		Base:  NewBase(),
		List:  change.NewChanges[ContainerUidRangeChange](),
		block: block,
	}
}

func NewContainerUidRangeFromDB(block uint32, containerId *uuid.UUID, base Base) *ContainerUidRange {
	return &ContainerUidRange{
		Base:        base,
		List:        change.NewChanges[ContainerUidRangeChange](),
		block:       block,
		containerId: containerId,
	}
}

func (r *ContainerUidRange) GetBlock() uint32 {
	return r.block
}

func (r *ContainerUidRange) GetContainerId() *uuid.UUID {
	return r.containerId
}

func (r *ContainerUidRange) SetContainerId(containerId *uuid.UUID) {
	if r.containerId == containerId {
		return
	}

	r.containerId = containerId
	r.TrackChange(ContainerUidRangeContainerIdChange)
}

type ContainerUidRangeRepository interface {
	FindFree(ctx context.Context) (*ContainerUidRange, error)
	GetNextBlock(ctx context.Context) (uint32, error)
	Insert(uidRange *ContainerUidRange)
	Update(uidRange *ContainerUidRange)
}
