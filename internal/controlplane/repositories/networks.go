package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type NetworkFilter struct {
	ids      *[]uuid.UUID
	name     *string
	statuses *[]models.NetworkStatus
}

func NewNetworkFilter() *NetworkFilter {
	return &NetworkFilter{}
}

func (f *NetworkFilter) Clone() *NetworkFilter {
	clone := *f
	return &clone
}

func (f *NetworkFilter) WithID(id uuid.UUID) *NetworkFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}

	return result
}

func (f *NetworkFilter) WithIDs(ids []uuid.UUID) *NetworkFilter {
	result := f.Clone()
	result.ids = &ids

	return result
}

func (f *NetworkFilter) HasIDs() bool {
	return f.ids != nil
}

func (f *NetworkFilter) GetIDs() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *NetworkFilter) WithName(name string) *NetworkFilter {
	result := f.Clone()
	result.name = &name

	return result
}

func (f *NetworkFilter) HasName() bool {
	return f.name != nil
}

func (f *NetworkFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

func (f *NetworkFilter) WithStatuses(statuses []models.NetworkStatus) *NetworkFilter {
	result := f.Clone()
	result.statuses = &statuses

	return result
}

func (f *NetworkFilter) HasStatuses() bool {
	return f.statuses != nil
}

func (f *NetworkFilter) GetStatuses() []models.NetworkStatus {
	return pointer.DerefOrZero(f.statuses)
}

type NetworkRepository interface {
	Any(ctx context.Context, filter *NetworkFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *NetworkFilter) (*models.Network, error)
	First(ctx context.Context, filter *NetworkFilter) (*models.Network, error)
	Find(ctx context.Context, id uuid.UUID) (*models.Network, error)
	List(ctx context.Context, filter *NetworkFilter) ([]*models.Network, error)
	Insert(network *models.Network)
	Update(network *models.Network)
	Delete(network *models.Network)
}
