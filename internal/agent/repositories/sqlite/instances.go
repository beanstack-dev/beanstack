package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/utils/logging"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type instance struct {
	sqliteBase
	controlPlaneId uuid.UUID
}

func (i *instance) Map() *repositories.Instance {
	return repositories.NewInstanceFromDB(
		i.controlPlaneId,
		i.MapBase(),
	)
}

type sqliteInstanceRepository struct {
	db *sql.DB
}

func NewSqliteInstanceRepository() repositories.InstanceRepository {
	return &sqliteInstanceRepository{}
}

func (r *sqliteInstanceRepository) selectQuery(filter *repositories.InstanceFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"control_plane_id",
	).From("instances")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasControlPlaneId() {
		s.Where(s.Equal("control_plane_id", filter.GetControlPlaneId()))
	}

	return s
}

func (r *sqliteInstanceRepository) First(ctx context.Context, filter *repositories.InstanceFilter) (*repositories.Instance, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

	var i instance
	err := row.Scan(&i.id, &i.controlPlaneId)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrInstanceNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return i.Map(), nil
}
