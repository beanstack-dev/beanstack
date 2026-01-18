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

	name   string
	serial string

	attachedInstanceId *uuid.UUID
	sizeBytes          uint64
}

func NewVolume(
	id uuid.UUID,
	name string,
	serial string,
	sizeBytes uint64,
) *Volume {
	return &Volume{
		Base:      NewBaseWithId(id),
		List:      change.NewChanges[VolumeChange](),
		name:      name,
		serial:    serial,
		sizeBytes: sizeBytes,
	}
}

func NewVolumeFromDB(
	name string,
	serial string,
	attachedInstanceId *uuid.UUID,
	sizeBytes uint64,
	base Base,
) *Volume {
	return &Volume{
		Base:               base,
		List:               change.NewChanges[VolumeChange](),
		name:               name,
		serial:             serial,
		attachedInstanceId: attachedInstanceId,
		sizeBytes:          sizeBytes,
	}
}

func (v *Volume) GetName() string {
	return v.name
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
	id                 *uuid.UUID
	attachedInstanceId *uuid.UUID
	name               *string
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
	result.id = &id
	return result
}

func (f *VolumeFilter) HasId() bool {
	return f.id != nil
}

func (f *VolumeFilter) GetId() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

func (f *VolumeFilter) WithAttachedInstanceId(attachedInstanceId uuid.UUID) *VolumeFilter {
	result := f.clone()
	result.attachedInstanceId = &attachedInstanceId
	return result
}

func (f *VolumeFilter) HasAttachedInstanceId() bool {
	return f.attachedInstanceId != nil
}

func (f *VolumeFilter) GetAttachedInstanceId() uuid.UUID {
	return pointer.DerefOrZero(f.attachedInstanceId)
}

func (f *VolumeFilter) WithName(name string) *VolumeFilter {
	result := f.clone()
	result.name = &name
	return result
}

func (f *VolumeFilter) HasName() bool {
	return f.name != nil
}

func (f *VolumeFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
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
