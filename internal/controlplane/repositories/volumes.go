package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type VolumeFilter struct {
	ids                *[]uuid.UUID
	name               *string
	poolID             *uuid.UUID
	statuses           *[]models.VolumeStatus
	attachedInstanceID *uuid.UUID
}

func NewVolumeFilter() *VolumeFilter {
	return &VolumeFilter{}
}

func (f *VolumeFilter) Clone() *VolumeFilter {
	clone := *f
	return &clone
}

func (f *VolumeFilter) WithID(id uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}

	return result
}

func (f *VolumeFilter) WithIDs(ids []uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.ids = &ids

	return result
}

func (f *VolumeFilter) HasIDs() bool {
	return f.ids != nil
}

func (f *VolumeFilter) GetIDs() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *VolumeFilter) WithName(name string) *VolumeFilter {
	result := f.Clone()
	result.name = &name

	return result
}

func (f *VolumeFilter) HasName() bool {
	return f.name != nil
}

func (f *VolumeFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

func (f *VolumeFilter) WithPoolID(poolID uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.poolID = &poolID

	return result
}

func (f *VolumeFilter) HasPoolID() bool {
	return f.poolID != nil
}

func (f *VolumeFilter) GetPoolID() uuid.UUID {
	return pointer.DerefOrZero(f.poolID)
}

func (f *VolumeFilter) WithAttachedInstanceID(attachedInstanceID uuid.UUID) *VolumeFilter {
	result := f.Clone()
	result.attachedInstanceID = &attachedInstanceID

	return result
}

func (f *VolumeFilter) HasAttachedInstanceID() bool {
	return f.attachedInstanceID != nil
}

func (f *VolumeFilter) GetAttachedInstanceID() uuid.UUID {
	return pointer.DerefOrZero(f.attachedInstanceID)
}

func (f *VolumeFilter) WithStatuses(statuses []models.VolumeStatus) *VolumeFilter {
	result := f.Clone()
	result.statuses = &statuses

	return result
}

func (f *VolumeFilter) HasStatuses() bool {
	return f.statuses != nil
}

func (f *VolumeFilter) GetStatuses() []models.VolumeStatus {
	return pointer.DerefOrZero(f.statuses)
}

type VolumeRepository interface {
	Any(ctx context.Context, filter *VolumeFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VolumeFilter) (*models.Volume, error)
	First(ctx context.Context, filter *VolumeFilter) (*models.Volume, error)
	Find(ctx context.Context, id uuid.UUID) (*models.Volume, error)
	List(ctx context.Context, filter *VolumeFilter) ([]*models.Volume, error)
	Insert(volume *models.Volume)
	Update(volume *models.Volume)
	Delete(volume *models.Volume)
}
