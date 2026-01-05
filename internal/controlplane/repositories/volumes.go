package repositories

import (
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type VolumeChange int

const (
	VolumeAttachedInstanceIdChange VolumeChange = iota
)

type Volume struct {
	Base
	change.List[VolumeChange]

	serial string

	attachedInstanceId *uuid.UUID
	sizeBytes          uint64
}

func NewVolume(
	id uuid.UUID,
	serial string,
	sizeBytes uint64,
) *Volume {
	return &Volume{
		Base:      NewBaseWithId(id),
		List:      change.NewChanges[VolumeChange](),
		serial:    serial,
		sizeBytes: sizeBytes,
	}
}

func NewVolumeFromDB(
	serial string,
	attachedInstanceId *uuid.UUID,
	sizeBytes uint64,
	base Base,
) *Volume {
	return &Volume{
		Base:               base,
		List:               change.NewChanges[VolumeChange](),
		serial:             serial,
		attachedInstanceId: attachedInstanceId,
		sizeBytes:          sizeBytes,
	}
}

func (v *Volume) GetSerial() string {
	return v.serial
}

func (v *Volume) GetAttachedInstanceId() *uuid.UUID {
	return v.attachedInstanceId
}

func (v *Volume) SetAttachedInstanceId(attachedInstanceId *uuid.UUID) {
	if v.attachedInstanceId == attachedInstanceId {
		return
	}

	v.attachedInstanceId = attachedInstanceId
	v.TrackChange(VolumeAttachedInstanceIdChange)
}

func (v *Volume) GetSizeBytes() uint64 {
	return v.sizeBytes
}

type VolumeFilter struct {
	Id                 *uuid.UUID
	AttachedInstanceId *uuid.UUID
}

func NewVolumeFilter() *VolumeFilter {
	return &VolumeFilter{}
}

func (f *VolumeFilter) clone() *VolumeFilter {
	clone := *f
	return &clone
}

func (f *VolumeFilter) WithId(id uuid.UUID) *VolumeFilter {
	result := f.clone()
	result.Id = &id
	return result
}

func (f *VolumeFilter) HasId() bool {
	return f.Id != nil
}

func (f *VolumeFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.Id)
}

func (f *VolumeFilter) WithAttachedInstanceId(attachedInstanceId uuid.UUID) *VolumeFilter {
	result := f.clone()
	result.AttachedInstanceId = &attachedInstanceId
	return result
}

func (f *VolumeFilter) HasAttachedInstanceId() bool {
	return f.AttachedInstanceId != nil
}

func (f *VolumeFilter) GetAttachedInstanceId() uuid.UUID {
	return pointer.DerefOrZero(f.AttachedInstanceId)
}

var ErrVolumeNotFound = errors.New("volume not found")

type VolumeRepository interface {
	Any(ctx context.Context, filter *VolumeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	First(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	List(ctx context.Context, filter *VolumeFilter) ([]*Volume, error)
	Insert(volume *Volume)
	Update(volume *Volume)
	Delete(volume *Volume)
}
