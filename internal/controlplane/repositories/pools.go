package repositories

import (
	"beanstack/internal/controlplane/models"
	"beanstack/internal/utils/pointer"
	"context"

	"github.com/google/uuid"
)

type PoolFilter struct {
	ids      *[]uuid.UUID
	name     *string
	scope    *models.PoolScope
	statuses *[]models.PoolStatus
}

func NewPoolFilter() *PoolFilter {
	return &PoolFilter{}
}

func (f *PoolFilter) Clone() *PoolFilter {
	clone := *f
	return &clone
}

func (f *PoolFilter) WithID(id uuid.UUID) *PoolFilter {
	result := f.Clone()
	result.ids = &[]uuid.UUID{id}

	return result
}

func (f *PoolFilter) WithIDs(ids []uuid.UUID) *PoolFilter {
	result := f.Clone()
	result.ids = &ids

	return result
}

func (f *PoolFilter) HasIDs() bool {
	return f.ids != nil
}

func (f *PoolFilter) GetIDs() []uuid.UUID {
	return pointer.DerefOrZero(f.ids)
}

func (f *PoolFilter) WithName(name string) *PoolFilter {
	result := f.Clone()
	result.name = &name

	return result
}

func (f *PoolFilter) HasName() bool {
	return f.name != nil
}

func (f *PoolFilter) GetName() string {
	return pointer.DerefOrZero(f.name)
}

func (f *PoolFilter) WithScope(scope models.PoolScope) *PoolFilter {
	result := f.Clone()
	result.scope = &scope

	return result
}

func (f *PoolFilter) HasScope() bool {
	return f.scope != nil
}

func (f *PoolFilter) GetScope() models.PoolScope {
	return pointer.DerefOrZero(f.scope)
}

func (f *PoolFilter) WithStatuses(statuses []models.PoolStatus) *PoolFilter {
	result := f.Clone()
	result.statuses = &statuses

	return result
}

func (f *PoolFilter) HasStatuses() bool {
	return f.statuses != nil
}

func (f *PoolFilter) GetStatuses() []models.PoolStatus {
	return pointer.DerefOrZero(f.statuses)
}

type PoolRepository interface {
	Any(ctx context.Context, filter *PoolFilter) (bool, error)
	FirstOrNil(ctx context.Context, filter *PoolFilter) (*models.Pool, error)
	First(ctx context.Context, filter *PoolFilter) (*models.Pool, error)
	Find(ctx context.Context, id uuid.UUID) (*models.Pool, error)
	List(ctx context.Context, filter *PoolFilter) ([]*models.Pool, error)
	Insert(pool *models.Pool)
	Update(pool *models.Pool)
	Delete(pool *models.Pool)
}
