package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Volume struct {
	Base

	instanceId uuid.UUID

	serial string

	rbdPool string
	rbdName string
}

func NewVolume(id uuid.UUID, instanceId uuid.UUID, serial string, rbdPool string, rbdName string) *Volume {
	return &Volume{
		Base:       NewBaseWithId(id),
		instanceId: instanceId,
		serial:     serial,
		rbdPool:    rbdPool,
		rbdName:    rbdName,
	}
}

func NewVolumeFromDB(base Base, instanceId uuid.UUID, serial string, rbdPool string, rbdName string) *Volume {
	return &Volume{
		Base:       base,
		instanceId: instanceId,
		serial:     serial,
		rbdPool:    rbdPool,
		rbdName:    rbdName,
	}
}

func (v *Volume) GetInstanceId() uuid.UUID {
	return v.instanceId
}

func (v *Volume) GetSerial() string {
	return v.serial
}

func (v *Volume) GetRbdPool() string {
	return v.rbdPool
}

func (v *Volume) GetRbdName() string {
	return v.rbdName
}

type VolumeFilter struct {
	Id         *uuid.UUID
	InstanceId *uuid.UUID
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

func (f *VolumeFilter) WithInstanceId(id uuid.UUID) *VolumeFilter {
	result := f.clone()
	result.InstanceId = &id
	return result
}

func (f *VolumeFilter) HasInstanceId() bool {
	return f.InstanceId != nil
}

func (f *VolumeFilter) GetInstanceId() uuid.UUID {
	return pointer.DerefOrZero(f.InstanceId)
}

var ErrVolumeNotFound = errors.New("volume not found")

type VolumeRepository interface {
	Any(ctx context.Context, filter *VolumeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	First(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	Find(ctx context.Context, id uuid.UUID) (*Volume, error)
	List(ctx context.Context, filter *VolumeFilter) ([]*Volume, error)
	Insert(volume *Volume)
}
