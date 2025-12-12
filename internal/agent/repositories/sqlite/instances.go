package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/logging"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
)

type instance struct {
	sqliteBase

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64
}

func (i *instance) scan(row *sql.Row) error {
	err := row.Scan(
		&i.id,
		&i.version,
		&i.cpuCount,
		&i.ramBytes,
		&i.diskBytes,
	)

	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func (i *instance) Map() *repositories.Instance {
	return repositories.NewInstanceFromDB(
		i.cpuCount,
		i.ramBytes,
		i.diskBytes,
		i.MapBase(),
	)
}

type InstanceRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteInstanceRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *InstanceRepository {
	return &InstanceRepository{
		db:            db,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *InstanceRepository) selectQuery(filter *repositories.InstanceFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
	).From("instances")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	return s
}

func (r *InstanceRepository) First(ctx context.Context, filter *repositories.InstanceFilter) (*repositories.Instance, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

	i := &instance{}
	err := i.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrInstanceNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return i.Map(), nil
}
