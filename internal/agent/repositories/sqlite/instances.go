package sqlite

import (
	"beanstack/internal/agent/repositories"
	"context"

	"github.com/google/uuid"
)

type sqliteInstance struct {
	sqliteBase
	controlPlaneId uuid.UUID
}

func (m *sqliteInstance) Map() *repositories.Instance {
	return repositories.NewInstanceFromDB(
		m.controlPlaneId,
		m.MapBase(),
	)
}

type sqliteInstanceRepository struct{}

func NewSqliteInstanceRepository() repositories.InstanceRepository {
	return &sqliteInstanceRepository{}
}

func (s sqliteInstanceRepository) First(ctx context.Context, filter *repositories.InstanceFilter) (*repositories.Instance, error) {
	//TODO implement me
	panic("implement me")
}
