package repositories

import (
	"beanstack/internal/agent/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type NetworkFilter struct {
	id *uuid.UUID
}

func NewNetworkFilter() *NetworkFilter {
	return &NetworkFilter{}
}

func (f *NetworkFilter) clone() *NetworkFilter {
	clone := *f
	return &clone
}

func (f *NetworkFilter) WithID(id uuid.UUID) *NetworkFilter {
	result := f.clone()
	result.id = &id

	return result
}

func (f *NetworkFilter) HasID() bool {
	return f.id != nil
}

func (f *NetworkFilter) GetID() uuid.UUID {
	return pointer.DerefOrZero(f.id)
}

type NetworkRepository interface {
	Any(ctx context.Context, filter *NetworkFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkFilter) (*models.Network, error)
	First(ctx context.Context, filter *NetworkFilter) (*models.Network, error)
	Find(ctx context.Context, id uuid.UUID) (*models.Network, error)
	Insert(network *models.Network)
	Update(network *models.Network)
	Delete(network *models.Network)
}
