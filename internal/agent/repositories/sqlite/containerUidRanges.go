package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type containerUidRange struct {
	sqliteBase

	block uint32

	containerId *string
}

func (r *containerUidRange) scan(row scan.Row) error {
	err := row.Scan(
		&r.id,
		&r.version,
		&r.block,
		&r.containerId,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapContainerUidRange(r *repositories.ContainerUidRange) *containerUidRange {
	var containerId *string
	if r.GetContainerId() != nil {
		containerId = pointer.To(r.GetContainerId().String())
	}

	return &containerUidRange{
		sqliteBase:  mapBase(r.Base),
		block:       r.GetBlock(),
		containerId: containerId,
	}
}

func (r *containerUidRange) Map() *repositories.ContainerUidRange {
	var containerId *uuid.UUID
	if r.containerId != nil {
		containerId = pointer.To(uuid.MustParse(*r.containerId))
	}

	return repositories.NewContainerUidRangeFromDB(
		r.block,
		containerId,
		r.MapBase(),
	)
}

type ContainerUidRangeRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteContainerUidRangeRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *ContainerUidRangeRepository {
	return &ContainerUidRangeRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *ContainerUidRangeRepository) selectQuery() *sqlbuilder.SelectBuilder {
	return sqlbuilder.Select(
		"id",
		"version",
		"block",
		"container_id",
	).From("container_uid_ranges")
}

func (r *ContainerUidRangeRepository) FindFree(ctx context.Context) (*repositories.ContainerUidRange, error) {
	s := r.selectQuery()
	s.Where(s.IsNull("container_id"))
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	item := &containerUidRange{}

	err := item.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return item.Map(), nil
}

func (r *ContainerUidRangeRepository) GetNextBlock(ctx context.Context) (uint32, error) {
	s := sqlbuilder.Select("coalesce(max(block) + 1, 0)")
	s.From("container_uid_ranges")

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	var next uint32

	err := r.dbFacade.QueryRowContext(ctx, query, args...).Scan(&next)
	if err != nil {
		return 0, fmt.Errorf("querying next block: %w", err)
	}

	return next, nil
}

func (r *ContainerUidRangeRepository) Insert(uidRange *repositories.ContainerUidRange) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, uidRange))
}

func (r *ContainerUidRangeRepository) ExecuteInsert(tx *sql.Tx, uidRange *repositories.ContainerUidRange) error {
	mapped := mapContainerUidRange(uidRange)

	s := sqlbuilder.InsertInto("container_uid_ranges")
	s.Cols(
		"id",
		"version",
		"block",
		"container_id",
	)
	s.Values(
		mapped.id,
		1,
		mapped.block,
		mapped.containerId,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	uidRange.SetVersion(1)
	uidRange.ClearChanges()

	return nil
}

func (r *ContainerUidRangeRepository) Update(uidRange *repositories.ContainerUidRange) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, uidRange))
}

func (r *ContainerUidRangeRepository) ExecuteUpdate(tx *sql.Tx, uidRange *repositories.ContainerUidRange) error {
	if !uidRange.HasChanges() {
		return nil
	}

	newVersion := uidRange.GetVersion().(int) + 1
	mapped := mapContainerUidRange(uidRange)

	s := sqlbuilder.Update("container_uid_ranges")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range uidRange.GetChanges() {
		switch field {
		case repositories.ContainerUidRangeContainerIdChange:
			s.SetMore(s.Assign("container_id", mapped.containerId))

		default:
			return fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", newVersion))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	result, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("getting rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return repositories.ErrConcurrentUpdate
	}

	uidRange.SetVersion(newVersion)
	uidRange.ClearChanges()

	return nil
}
