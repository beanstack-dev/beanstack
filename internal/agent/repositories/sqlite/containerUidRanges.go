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

type containerUIDRange struct {
	sqliteBase

	block uint32

	containerID *string
}

func (r *containerUIDRange) scan(row scan.Row) error {
	err := row.Scan(
		&r.id,
		&r.version,
		&r.block,
		&r.containerID,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapContainerUIDRange(r *repositories.ContainerUIDRange) *containerUIDRange {
	var containerID *string
	if r.GetContainerID() != nil {
		containerID = pointer.To(r.GetContainerID().String())
	}

	return &containerUIDRange{
		sqliteBase:  mapBase(r.Base),
		block:       r.GetBlock(),
		containerID: containerID,
	}
}

func (r *containerUIDRange) Map() *repositories.ContainerUIDRange {
	var containerID *uuid.UUID
	if r.containerID != nil {
		containerID = pointer.To(uuid.MustParse(*r.containerID))
	}

	return repositories.NewContainerUIDRangeFromDB(
		r.block,
		containerID,
		r.MapBase(),
	)
}

type ContainerUIDRangeRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteContainerUIDRangeRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *ContainerUIDRangeRepository {
	return &ContainerUIDRangeRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *ContainerUIDRangeRepository) selectQuery() *sqlbuilder.SelectBuilder {
	return sqlbuilder.Select(
		"id",
		"version",
		"block",
		"container_id",
	).From("container_uid_ranges")
}

func (r *ContainerUIDRangeRepository) FindFree(ctx context.Context) (*repositories.ContainerUIDRange, error) {
	s := r.selectQuery()
	s.Where(s.IsNull("container_id"))
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	item := &containerUIDRange{}

	err := item.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return item.Map(), nil
}

func (r *ContainerUIDRangeRepository) GetNextBlock(ctx context.Context) (uint32, error) {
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

func (r *ContainerUIDRangeRepository) Insert(uidRange *repositories.ContainerUIDRange) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, uidRange))
}

func (r *ContainerUIDRangeRepository) ExecuteInsert(ctx context.Context, tx *sql.Tx, uidRange *repositories.ContainerUIDRange) error {
	mapped := mapContainerUIDRange(uidRange)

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
		mapped.containerID,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(ctx, query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	uidRange.SetVersion(1)
	uidRange.ClearChanges()

	return nil
}

func (r *ContainerUIDRangeRepository) Update(uidRange *repositories.ContainerUIDRange) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, uidRange))
}

func (r *ContainerUIDRangeRepository) ExecuteUpdate(ctx context.Context, tx *sql.Tx, uidRange *repositories.ContainerUIDRange) error {
	if !uidRange.HasChanges() {
		return nil
	}

	newVersion := uidRange.GetVersion().(int) + 1
	mapped := mapContainerUIDRange(uidRange)

	s := sqlbuilder.Update("container_uid_ranges")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range uidRange.GetChanges() {
		switch field {
		case repositories.ContainerUIDRangeContainerIDChange:
			s.SetMore(s.Assign("container_id", mapped.containerID))

		default:
			return fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", newVersion))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	result, err := tx.ExecContext(ctx, query, params...)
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
