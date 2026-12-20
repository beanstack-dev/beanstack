package models

import (
	"beanstack/internal/utils/change"
	"errors"

	"github.com/google/uuid"
)

type ContainerUIDRangeChange int

const (
	ContainerUIDRangeContainerIDChange ContainerUIDRangeChange = iota
)

type ContainerUIDRange struct {
	Base
	change.List[ContainerUIDRangeChange]

	block uint32

	containerID *uuid.UUID
}

func NewContainerUIDRange(block uint32) *ContainerUIDRange {
	return &ContainerUIDRange{
		Base:  NewBase(),
		List:  change.NewChanges[ContainerUIDRangeChange](),
		block: block,
	}
}

func NewContainerUIDRangeFromDB(block uint32, containerID *uuid.UUID, base Base) *ContainerUIDRange {
	return &ContainerUIDRange{
		Base:        base,
		List:        change.NewChanges[ContainerUIDRangeChange](),
		block:       block,
		containerID: containerID,
	}
}

func (r *ContainerUIDRange) GetBlock() uint32 {
	return r.block
}

func (r *ContainerUIDRange) GetContainerID() *uuid.UUID {
	return r.containerID
}

func (r *ContainerUIDRange) SetContainerID(containerID *uuid.UUID) {
	if r.containerID == containerID {
		return
	}

	r.containerID = containerID
	r.TrackChange(ContainerUIDRangeContainerIDChange)
}

var ErrContainerUIDRangeBlockContended = errors.New("container uid range block contended")
