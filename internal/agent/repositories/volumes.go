package repositories

import (
	"beanstack/internal/utils/pointer"
	"context"
	"errors"

	"github.com/google/uuid"
)

type Volume struct {
	Base

	vmId uuid.UUID

	serial string

	rbdPool string
	rbdName string
}

func NewVolume(id uuid.UUID, vmId uuid.UUID, serial string, rbdPool string, rbdName string) *Volume {
	return &Volume{
		Base:    NewBaseWithId(id),
		vmId:    vmId,
		serial:  serial,
		rbdPool: rbdPool,
		rbdName: rbdName,
	}
}

func NewVolumeFromDB(base Base, vmId uuid.UUID, serial string, rbdPool string, rbdName string) *Volume {
	return &Volume{
		Base:    base,
		vmId:    vmId,
		serial:  serial,
		rbdPool: rbdPool,
		rbdName: rbdName,
	}
}

func (v *Volume) GetVmId() uuid.UUID {
	return v.vmId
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
	Id   *uuid.UUID
	VmId *uuid.UUID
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

func (f *VolumeFilter) WithVmId(id uuid.UUID) *VolumeFilter {
	result := f.clone()
	result.VmId = &id
	return result
}

func (f *VolumeFilter) HasVmId() bool {
	return f.VmId != nil
}

func (f *VolumeFilter) GetVmId() uuid.UUID {
	return pointer.DerefOrZero(f.VmId)
}

var ErrVolumeNotFound = errors.New("volume not found")

type VolumeRepository interface {
	Any(ctx context.Context, filter *VolumeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	First(ctx context.Context, filter *VolumeFilter) (*Volume, error)
	Find(ctx context.Context, id uuid.UUID) (*Volume, error)
	List(ctx context.Context, filter *VolumeFilter) ([]*Volume, error)
	Insert(volume *Volume)
	Delete(volume *Volume)
}
