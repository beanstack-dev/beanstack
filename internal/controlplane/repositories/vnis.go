package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type VniFilter struct {
	id *uuid.UUID
}

func NewVniFilter() *VniFilter {
	return &VniFilter{}
}

func (f *VniFilter) clone() *VniFilter {
	clone := *f
	return &clone
}

func (f *VniFilter) WithID(id uuid.UUID) *VniFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *VniFilter) HasID() bool {
	return f.id != nil
}

func (f *VniFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

type VniRepository interface {
	Any(ctx context.Context, filter *VniFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VniFilter) (*models.Vni, error)
	First(ctx context.Context, filter *VniFilter) (*models.Vni, error)
	Find(ctx context.Context, id uuid.UUID) (*models.Vni, error)
	FindFree(ctx context.Context) (*models.Vni, error)
	GetNextVni(ctx context.Context) (uint32, error)
	Insert(vni *models.Vni)
	Update(vni *models.Vni)
}
