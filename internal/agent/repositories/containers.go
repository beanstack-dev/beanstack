package repositories

import (
	"beanstack/internal/agent/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type ContainerFilter struct {
	id *uuid.UUID
}

func NewContainerFilter() *ContainerFilter {
	return &ContainerFilter{}
}

func (f *ContainerFilter) clone() *ContainerFilter {
	clone := *f
	return &clone
}

func (f *ContainerFilter) WithID(id uuid.UUID) *ContainerFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *ContainerFilter) HasID() bool {
	return f.id != nil
}

func (f *ContainerFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

type ContainerRepository interface {
	Any(ctx context.Context, filter *ContainerFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *ContainerFilter) (*models.Container, error)
	First(ctx context.Context, filter *ContainerFilter) (*models.Container, error)
	Find(ctx context.Context, id uuid.UUID) (*models.Container, error)
	List(ctx context.Context, filter *ContainerFilter) ([]*models.Container, error)
	Insert(container *models.Container)
	Update(container *models.Container)
	Delete(container *models.Container)
}
