package repositories

import (
	"beanstack/internal/agent/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type VMFilter struct {
	id *uuid.UUID
}

func NewVMFilter() *VMFilter {
	return &VMFilter{}
}

func (f *VMFilter) clone() *VMFilter {
	clone := *f
	return &clone
}

func (f *VMFilter) WithID(id uuid.UUID) *VMFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *VMFilter) HasID() bool {
	return f.id != nil
}

func (f *VMFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

type VMRepository interface {
	Any(ctx context.Context, filter *VMFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *VMFilter) (*models.VM, error)
	First(ctx context.Context, filter *VMFilter) (*models.VM, error)
	Find(ctx context.Context, id uuid.UUID) (*models.VM, error)
	List(ctx context.Context, filter *VMFilter) ([]*models.VM, error)
	Insert(vm *models.VM)
	Update(vm *models.VM)
	Delete(vm *models.VM)
}
