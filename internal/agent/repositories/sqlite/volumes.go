package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type volume struct {
	sqliteBase

	instanceId string
	serial     string

	rbdPool string
	rbdName string
}

func (v *volume) scan(row scan.Row) error {
	err := row.Scan(
		&v.id,
		&v.version,
		&v.instanceId,
		&v.serial,
		&v.rbdPool,
		&v.rbdName,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapVolume(v *repositories.Volume) *volume {
	return &volume{
		sqliteBase: mapBase(v.Base),
		instanceId: v.GetInstanceId().String(),
		serial:     v.GetSerial(),
		rbdPool:    v.GetRbdPool(),
		rbdName:    v.GetRbdName(),
	}
}

func (v *volume) Map() *repositories.Volume {
	return repositories.NewVolumeFromDB(
		v.sqliteBase.MapBase(),
		uuid.MustParse(v.instanceId),
		v.serial,
		v.rbdPool,
		v.rbdName,
	)
}

type VolumeRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteVolumeRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *VolumeRepository {
	return &VolumeRepository{
		db:            db,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *VolumeRepository) selectQuery(filter *repositories.VolumeFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"instance_id",
		"serial",
		"rbd_pool",
		"rbd_name",
	).From("volumes")

	if filter.HasInstanceId() {
		s.Where(s.Equal("instance_id", filter.GetInstanceId().String()))
	}

	return s
}

func (r *VolumeRepository) Any(ctx context.Context, filter *repositories.VolumeFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVolumeNotFound) {
		return false, nil
	}

	return true, err
}

func (r *VolumeRepository) FirstOrNil(ctx context.Context, filter *repositories.VolumeFilter) (*repositories.Volume, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVolumeNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *VolumeRepository) First(ctx context.Context, filter *repositories.VolumeFilter) (*repositories.Volume, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

	v := &volume{}
	err := v.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrVolumeNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return v.Map(), nil
}

func (r *VolumeRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Volume, error) {
	return r.First(ctx, repositories.NewVolumeFilter().WithInstanceId(id))
}

func (r *VolumeRepository) List(ctx context.Context, filter *repositories.VolumeFilter) ([]*repositories.Volume, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying sqlite: %w", err)
	}
	defer rows.Close()

	volumes := make([]*repositories.Volume, 0)
	for rows.Next() {
		v := &volume{}
		err := v.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		volumes = append(volumes, v.Map())
	}

	return volumes, nil
}

func (r *VolumeRepository) Insert(volume *repositories.Volume) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, volume))
}

func (r *VolumeRepository) ExecuteInsert(tx *sql.Tx, volume *repositories.Volume) error {
	mapped := mapVolume(volume)

	s := sqlbuilder.InsertInto("volumes")
	s.Cols(
		"id",
		"version",
		"instance_id",
		"serial",
		"rbd_pool",
		"rbd_name",
	)
	s.Values(
		mapped.id,
		1,
		mapped.instanceId,
		mapped.serial,
		mapped.rbdPool,
		mapped.rbdName,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	volume.SetVersion(1)
	return nil
}
