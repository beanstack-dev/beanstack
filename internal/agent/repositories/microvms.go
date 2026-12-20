package repositories

import (
	"beanstack/internal/agent/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type MicroVMFilter struct {
	id *uuid.UUID
}

func NewMicroVMFilter() *MicroVMFilter {
	return &MicroVMFilter{}
}

func (f *MicroVMFilter) clone() *MicroVMFilter {
	clone := *f
	return &clone
}

func (f *MicroVMFilter) WithID(id uuid.UUID) *MicroVMFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *MicroVMFilter) HasID() bool {
	return f.id != nil
}

func (f *MicroVMFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

type MicroVMRepository interface {
	Any(ctx context.Context, filter *MicroVMFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *MicroVMFilter) (*models.MicroVM, error)
	First(ctx context.Context, filter *MicroVMFilter) (*models.MicroVM, error)
	Find(ctx context.Context, id uuid.UUID) (*models.MicroVM, error)
	List(ctx context.Context, filter *MicroVMFilter) ([]*models.MicroVM, error)
	Insert(microVM *models.MicroVM)
	Update(microVM *models.MicroVM)
	Delete(microVM *models.MicroVM)
}
