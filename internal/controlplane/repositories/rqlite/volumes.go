package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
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
	name   string
	serial string

	poolId string
	nodeId *string

	sizeBytes uint64
	content   string

	status      string
	statusError *string

	attachedInstanceId *string
	destination        *string
}

func scanVolume(values []any) (*volume, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	name := values[idx.Next()].(string)
	serial := values[idx.Next()].(string)

	poolId := values[idx.Next()].(string)

	var nodeId *string

	value := values[idx.Next()]
	if value != nil {
		nodeId = pointer.To(value.(string))
	}

	sizeBytes, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing size bytes: %w", err)
	}

	content := values[idx.Next()].(string)

	status := values[idx.Next()].(string)

	var statusError *string

	value = values[idx.Next()]
	if value != nil {
		statusError = pointer.To(value.(string))
	}

	var attachedInstanceId *string

	value = values[idx.Next()]
	if value != nil {
		attachedInstanceId = pointer.To(value.(string))
	}

	var destination *string

	value = values[idx.Next()]
	if value != nil {
		destination = pointer.To(value.(string))
	}

	return &volume{
		base: base{
			id:      id,
			version: int(version),
		},
		name:               name,
		serial:             serial,
		poolId:             poolId,
		nodeId:             nodeId,
		sizeBytes:          uint64(sizeBytes),
		content:            content,
		status:             status,
		statusError:        statusError,
		attachedInstanceId: attachedInstanceId,
		destination:        destination,
	}, nil
}

func mapVolume(v *repositories.Volume) *volume {
	var nodeId *string
	if v.GetNodeId() != nil {
		nodeId = pointer.To(v.GetNodeId().String())
	}

	var attachedInstanceId *string
	if v.GetAttachedInstanceId() != nil {
		attachedInstanceId = pointer.To(v.GetAttachedInstanceId().String())
	}

	return &volume{
		base:               mapBase(v.Base),
		name:               v.GetName(),
		serial:             v.GetSerial(),
		poolId:             v.GetPoolId().String(),
		nodeId:             nodeId,
		sizeBytes:          v.GetSizeBytes(),
		content:            string(v.GetContent()),
		status:             string(v.GetStatus()),
		statusError:        v.GetStatusError(),
		attachedInstanceId: attachedInstanceId,
		destination:        v.GetDestination(),
	}
}

func (v *volume) Map() *repositories.Volume {
	var nodeId *uuid.UUID
	if v.nodeId != nil {
		nodeId = pointer.To(uuid.MustParse(*v.nodeId))
	}

	var attachedInstanceId *uuid.UUID
	if v.attachedInstanceId != nil {
		attachedInstanceId = pointer.To(uuid.MustParse(*v.attachedInstanceId))
	}

	return repositories.NewVolumeFromDB(
		v.name,
		v.serial,
		uuid.MustParse(v.poolId),
		nodeId,
		v.sizeBytes,
		repositories.VolumeContent(v.content),
		repositories.VolumeStatus(v.status),
		v.statusError,
		attachedInstanceId,
		v.destination,
		v.base.MapBase(),
	)
}

type VolumeRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteVolumeRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *VolumeRepository {
	return &VolumeRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *VolumeRepository) selectQuery(filter *repositories.VolumeFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"name",
		"serial",
		"pool_id",
		"node_id",
		"size_bytes",
		"content",
		"status",
		"status_error",
		"attached_instance_id",
		"destination",
	).From("volumes")

	if filter.HasIds() {
		ids := filter.GetIds()
		if len(ids) == 1 {
			s.Where(s.Equal("id", ids[0]))
		} else {
			values := make([]any, 0, len(ids))
			for _, id := range ids {
				values = append(values, id)
			}

			s.Where(s.In("id", values...))
		}
	}

	if filter.HasName() {
		s.Where(s.Equal("name", filter.GetName()))
	}

	if filter.HasPoolId() {
		s.Where(s.Equal("pool_id", filter.GetPoolId()))
	}

	if filter.HasAttachedInstanceId() {
		s.Where(s.Equal("attached_instance_id", filter.GetAttachedInstanceId()))
	}

	if filter.HasStatuses() {
		statuses := filter.GetStatuses()

		values := make([]any, 0, len(statuses))
		for _, status := range statuses {
			values = append(values, string(status))
		}

		s.Where(s.In("status", values...))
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

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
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

func (r *VolumeRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Volume, error) {
	return r.First(ctx, repositories.NewVolumeFilter().WithId(id))
}

func (r *VolumeRepository) List(ctx context.Context, filter *repositories.VolumeFilter) ([]*repositories.Volume, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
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

	volumes := make([]*repositories.Volume, 0, len(result.Values))
	for _, row := range result.Values {
		v, err := scanVolume(row)
		if err != nil {
			return nil, fmt.Errorf("scanning volume: %w", err)
		}

		volumes = append(volumes, v.Map())
	}

	return volumes, nil
}

func (r *VolumeRepository) Insert(volume *repositories.Volume) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, volume))
}

func (r *VolumeRepository) CreateInsertStatement(volume *repositories.Volume) *rqlitehttp.SQLStatement {
	mapped := mapVolume(volume)

	s := sqlbuilder.InsertInto("volumes")
	s.Cols(
		"id",
		"version",
		"name",
		"serial",
		"pool_id",
		"node_id",
		"size_bytes",
		"content",
		"status",
		"status_error",
		"attached_instance_id",
		"destination",
	)
	s.Values(
		mapped.id,
		1,
		mapped.name,
		mapped.serial,
		mapped.poolId,
		mapped.nodeId,
		mapped.sizeBytes,
		mapped.content,
		mapped.status,
		mapped.statusError,
		mapped.attachedInstanceId,
		mapped.destination,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	volume.SetVersion(1)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *VolumeRepository) Update(volume *repositories.Volume) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, volume))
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
		case repositories.VolumeStatusChange:
			s.SetMore(s.Assign("status", mapped.status))

		case repositories.VolumeStatusErrorChange:
			s.SetMore(s.Assign("status_error", mapped.statusError))

		case repositories.VolumeAttachedInstanceIdChange:
			s.SetMore(s.Assign("attached_instance_id", mapped.attachedInstanceId))

		case repositories.VolumeDestinationChange:
			s.SetMore(s.Assign("destination", mapped.destination))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", volume.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	volume.SetVersion(volume.NextVersion())
	volume.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *VolumeRepository) CreateDeleteStatement(volume *repositories.Volume) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("volumes")
	s.Where(s.Equal("id", volume.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *VolumeRepository) Delete(volume *repositories.Volume) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, volume))
}
