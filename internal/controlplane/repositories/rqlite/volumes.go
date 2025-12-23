package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/logging"
	"beanstack/internal/utils/pointer"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type volume struct {
	base
	cephId             string
	attachedInstanceId *string
	sizeBytes          uint64
}

func scanVolume(values []any) (*volume, error) {
	version, err := values[1].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	sizeBytes, err := values[4].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing size bytes: %w", err)
	}

	return &volume{
		base: base{
			id:      values[0].(string),
			version: int(version),
		},
		cephId:             values[2].(string),
		attachedInstanceId: values[3].(*string),
		sizeBytes:          uint64(sizeBytes),
	}, nil
}

func mapVolume(v *repositories.Volume) *volume {
	var attachedInstanceId *string
	if v.GetAttachedInstanceId() != nil {
		attachedInstanceId = pointer.To(v.GetAttachedInstanceId().String())
	}

	return &volume{
		base:               mapBase(v.Base),
		cephId:             v.GetCephId(),
		attachedInstanceId: attachedInstanceId,
		sizeBytes:          v.GetSizeBytes(),
	}
}

func (v *volume) Map() *repositories.Volume {
	var attachedInstanceId *uuid.UUID
	if v.attachedInstanceId != nil {
		attachedInstanceId = pointer.To(uuid.MustParse(*v.attachedInstanceId))
	}

	return repositories.NewVolumeFromDB(
		v.cephId,
		attachedInstanceId,
		v.sizeBytes,
		v.MapBase(),
	)
}

type VolumeRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteVolumeRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *VolumeRepository {
	return &VolumeRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *VolumeRepository) selectQuery(filter *repositories.VolumeFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"ceph_id",
		"attached_instance_id",
		"size_bytes",
	).From("volumes")

	if filter.HasCephId() {
		s.Where(s.Equal("ceph_id", filter.GetCephId()))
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
	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrVolumeNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrVolumeNotFound
	}

	v, err := scanVolume(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning volume: %w", err)
	}

	return v.Map(), nil
}

func (r *VolumeRepository) Insert(_ context.Context, volume *repositories.Volume) error {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, volume))
	return nil
}

func (r *VolumeRepository) CreateInsertStatement(volume *repositories.Volume) *rqlitehttp.SQLStatement {
	mapped := mapVolume(volume)

	s := sqlbuilder.InsertInto("volumes")
	s.Cols(
		"id",
		"version",
		"ceph_id",
		"attached_instance_id",
		"size_bytes",
	)
	s.Values(
		mapped.id,
		mapped.version,
		mapped.cephId,
		mapped.attachedInstanceId,
		mapped.sizeBytes,
	)

	query, params := s.Build()
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *VolumeRepository) Update(_ context.Context, volume *repositories.Volume) error {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, volume))
	return nil
}

func (r *VolumeRepository) CreateUpdateStatement(volume *repositories.Volume) (*rqlitehttp.SQLStatement, error) {
	if !volume.HasChanges() {
		return nil, nil
	}

	mapped := mapVolume(volume)

	s := sqlbuilder.Update("volumes")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range volume.GetChanges() {
		switch field {
		case repositories.VolumeAttachedInstanceIdChange:
			s.SetMore(s.Assign("attached_instance_id", mapped.attachedInstanceId))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", mapped.version+1))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	volume.SetVersion(mapped.version + 1)
	volume.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *VolumeRepository) Delete(_ context.Context, volume *repositories.Volume) error {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, volume))
	return nil
}

func (r *VolumeRepository) CreateDeleteStatement(volume *repositories.Volume) (*rqlitehttp.SQLStatement, error) {
	s := sqlbuilder.DeleteFrom("volumes")
	s.Where(s.Equal("id", volume.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}
