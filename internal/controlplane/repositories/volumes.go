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

	cephId             string
	attachedInstanceId *uuid.UUID
	sizeBytes          uint64
}

func NewVolume(
	cephId string,
	sizeBytes uint64,
) *Volume {
	return &Volume{
		Base:      NewBase(),
		List:      change.NewChanges[VolumeChange](),
		cephId:    cephId,
		sizeBytes: sizeBytes,
	}
}

func NewVolumeFromDB(
	cephId string,
	attachedInstanceId *uuid.UUID,
	sizeBytes uint64,
	base Base,
) *Volume {
	return &Volume{
		Base:               base,
		List:               change.NewChanges[VolumeChange](),
		cephId:             cephId,
		attachedInstanceId: attachedInstanceId,
		sizeBytes:          sizeBytes,
	}
}

func (v *Volume) GetCephId() string {
	return v.cephId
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
	CephId *string
}

func NewVolumeFilter() *VolumeFilter {
	return &VolumeFilter{}
}

func (f *VolumeFilter) clone() *VolumeFilter {
	clone := *f
	return &clone
}

func (f *VolumeFilter) WithCephId(cephId string) *VolumeFilter {
	result := f.clone()
	result.CephId = &cephId
	return result
}

func (f *VolumeFilter) HasCephId() bool {
	return f.CephId != nil
}

func (f *VolumeFilter) GetCephId() string {
	return pointer.DerefOrZero(f.CephId)
}

var ErrVolumeNotFound = errors.New("volume not found")

type VolumeRepository interface {
	Any(ctx context.Context, filter *VolumeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	First(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	Insert(ctx context.Context, volume *Volume) error
	Update(ctx context.Context, volume *Volume) error
	Delete(ctx context.Context, volume *Volume) error
}
