package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type instance struct {
	base

	kind string
	name string

	desiredState string
	currentState string

	nodeId            string
	reservationStatus string
	reservationError  *string

	imageId *string

	nodePool        string
	arch            string
	schedulingGroup string

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	networkOrder string

	details string

	serialNumber string
}

func scanInstance(values []any) (*instance, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	kind := values[idx.Next()].(string)

	name := values[idx.Next()].(string)

	desiredState := values[idx.Next()].(string)
	currentState := values[idx.Next()].(string)

	nodeId := values[idx.Next()].(string)
	reservationStatus := values[idx.Next()].(string)
	reservationError := scanNullable[string](values[idx.Next()])

	imageId := scanNullable[string](values[idx.Next()])

	nodePool := values[idx.Next()].(string)
	arch := values[idx.Next()].(string)
	schedulingGroup := values[idx.Next()].(string)

	cpuCount, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing cpu count: %w", err)
	}

	ramBytes, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing ram bytes: %w", err)
	}

	diskBytes, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing disk bytes: %w", err)
	}

	readonlyDisk := values[idx.Next()].(bool)

	networkOrder := values[idx.Next()].(string)

	details := values[idx.Next()].(string)

	serialNumber := values[idx.Next()].(string)

	return &instance{
		base: base{
			id:      id,
			version: int(version),
		},
		kind:              kind,
		name:              name,
		desiredState:      desiredState,
		currentState:      currentState,
		imageId:           imageId,
		nodeId:            nodeId,
		reservationStatus: reservationStatus,
		reservationError:  reservationError,
		nodePool:          nodePool,
		arch:              arch,
		schedulingGroup:   schedulingGroup,
		cpuCount:          uint32(cpuCount),
		ramBytes:          uint64(ramBytes),
		diskBytes:         uint64(diskBytes),
		readonlyDisk:      readonlyDisk,
		networkOrder:      networkOrder,
		details:           details,
		serialNumber:      serialNumber,
	}, nil
}

func mapInstance(i *repositories.Instance) *instance {
	networkOrderIds := make([]string, 0, len(i.GetNetworkOrder()))
	for _, id := range i.GetNetworkOrder() {
		networkOrderIds = append(networkOrderIds, id.String())
	}

	networkOrder := strings.Join(networkOrderIds, ",")

	detailsJson, err := json.Marshal(i.GetDetails())
	if err != nil {
		logging.Logger.Panicf("failed to marshal instance details: %s", err)
	}

	var imageId *string
	if i.GetImageId() != nil {
		imageId = pointer.To(i.GetImageId().String())
	}

	return &instance{
		base:              mapBase(i.Base),
		kind:              string(i.GetKind()),
		name:              i.GetName(),
		desiredState:      string(i.GetDesiredState()),
		currentState:      string(i.GetCurrentState()),
		nodeId:            i.GetNodeId().String(),
		reservationStatus: string(i.GetReservationStatus()),
		reservationError:  i.GetReservationError(),
		imageId:           imageId,
		nodePool:          i.GetNodePool(),
		arch:              i.GetArch(),
		schedulingGroup:   i.GetSchedulingGroup(),
		cpuCount:          i.GetCpuCount(),
		ramBytes:          i.GetRamBytes(),
		diskBytes:         i.GetDiskBytes(),
		readonlyDisk:      i.GetReadonlyDisk(),
		networkOrder:      networkOrder,
		details:           string(detailsJson),
		serialNumber:      i.GetSerialNumber(),
	}
}

func (i *instance) Map() *repositories.Instance {
	splitNetworkOrder := strings.Split(i.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(splitNetworkOrder))
	for _, part := range splitNetworkOrder {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	var details repositories.InstanceDetails

	switch repositories.InstanceKind(i.kind) {
	case repositories.InstanceKindVm:
		var vmDetails repositories.VmDetails

		err := json.Unmarshal([]byte(i.details), &vmDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vm details: %s", err)
		}

		details = &vmDetails

	case repositories.InstanceKindMicroVM:
		var micoVmDetails repositories.MicoVmDetails

		err := json.Unmarshal([]byte(i.details), &micoVmDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal microvm details: %s", err)
		}

		details = &micoVmDetails

	case repositories.InstanceKindContainer:
		var containerDetails repositories.ContainerDetails

		err := json.Unmarshal([]byte(i.details), &containerDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal container details: %s", err)
		}

		details = &containerDetails

	default:
		logging.Logger.Panicf("unknown instance kind: %s", i.kind)
	}

	var imageId *uuid.UUID
	if i.imageId != nil {
		imageId = pointer.To(uuid.MustParse(*i.imageId))
	}

	return repositories.NewInstanceFromDb(
		i.name,
		repositories.InstanceState(i.desiredState),
		repositories.InstanceState(i.currentState),
		uuid.MustParse(i.nodeId),
		repositories.ReservationStatus(i.reservationStatus),
		i.reservationError,
		imageId,
		i.nodePool,
		i.arch,
		i.schedulingGroup,
		i.cpuCount,
		i.ramBytes,
		i.diskBytes,
		i.readonlyDisk,
		networkOrder,
		details,
		i.serialNumber,
		i.MapBase(),
	)
}

type InstanceRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteInstanceRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *InstanceRepository {
	return &InstanceRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *InstanceRepository) selectQuery(filter *repositories.InstanceFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"kind",
		"name",
		"desired_state",
		"current_state",
		"node_id",
		"reservation_status",
		"reservation_error",
		"image_id",
		"node_pool",
		"arch",
		"scheduling_group",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"network_order",
		"details",
		"serial_number",
	).From("instances")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasNodeId() {
		s.Where(s.Equal("node_id", filter.GetNodeId().String()))
	}

	if filter.HasName() {
		s.Where(s.Equal("name", filter.GetName()))
	}

	if filter.HasReservationStatus() {
		s.Where(s.Equal("reservation_status", filter.GetReservationStatus()))
	}

	return s
}

func (r *InstanceRepository) Any(ctx context.Context, filter *repositories.InstanceFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrInstanceNotFound) {
		return false, nil
	}

	return true, err
}

func (r *InstanceRepository) FirstOrNil(ctx context.Context, filter *repositories.InstanceFilter) (*repositories.Instance, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrInstanceNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *InstanceRepository) First(ctx context.Context, filter *repositories.InstanceFilter) (*repositories.Instance, error) {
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
		return nil, repositories.ErrInstanceNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrInstanceNotFound
	}

	i, err := scanInstance(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning instance: %w", err)
	}

	return i.Map(), nil
}

func (r *InstanceRepository) List(ctx context.Context, filter *repositories.InstanceFilter) ([]*repositories.Instance, error) {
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
		return nil, nil
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, nil
	}

	instances := make([]*repositories.Instance, 0, len(result.Values))
	for _, row := range result.Values {
		i, err := scanInstance(row)
		if err != nil {
			return nil, fmt.Errorf("scanning instance: %w", err)
		}

		instances = append(instances, i.Map())
	}

	return instances, nil
}

func (r *InstanceRepository) Insert(instance *repositories.Instance) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, instance))
}

func (r *InstanceRepository) CreateInsertStatement(instance *repositories.Instance) *rqlitehttp.SQLStatement {
	mapped := mapInstance(instance)

	s := sqlbuilder.InsertInto("instances")
	s.Cols(
		"id",
		"version",
		"kind",
		"name",
		"desired_state",
		"current_state",
		"node_id",
		"reservation_status",
		"reservation_error",
		"image_id",
		"node_pool",
		"arch",
		"scheduling_group",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"network_order",
		"details",
		"serial_number",
	)
	s.Values(
		mapped.id,
		1,
		mapped.kind,
		mapped.name,
		mapped.desiredState,
		mapped.currentState,
		mapped.nodeId,
		mapped.reservationStatus,
		mapped.reservationError,
		mapped.imageId,
		mapped.nodePool,
		mapped.arch,
		mapped.schedulingGroup,
		mapped.cpuCount,
		mapped.ramBytes,
		mapped.diskBytes,
		mapped.readonlyDisk,
		mapped.networkOrder,
		mapped.details,
		mapped.serialNumber,
	)

	query, parms := s.BuildWithFlavor(sqlbuilder.SQLite)

	instance.SetVersion(1)
	instance.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: parms,
	}
}

func (r *InstanceRepository) Update(instance *repositories.Instance) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, instance))
}

func (r *InstanceRepository) CreateUpdateStatement(instance *repositories.Instance) (*rqlitehttp.SQLStatement, error) {
	if !instance.HasChanges() {
		return nil, nil
	}

	mapped := mapInstance(instance)

	s := sqlbuilder.Update("instances")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range instance.GetChanges() {
		switch field {
		case repositories.InstanceReservationStatusChange:
			s.SetMore(s.Assign("reservation_status", mapped.reservationStatus))

		case repositories.InstanceDesiredStateChange:
			s.SetMore(s.Assign("desired_state", mapped.desiredState))

		case repositories.InstanceCurrentStateChange:
			s.SetMore(s.Assign("current_state", mapped.currentState))

		case repositories.InstanceReservationErrorChange:
			s.SetMore(s.Assign("reservation_error", mapped.reservationError))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", instance.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	instance.SetVersion(instance.NextVersion())
	instance.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *InstanceRepository) Delete(instance *repositories.Instance) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, instance))
}

func (r *InstanceRepository) CreateDeleteStatement(instance *repositories.Instance) (*rqlitehttp.SQLStatement, error) {
	s := sqlbuilder.DeleteFrom("instances")
	s.Where(s.Equal("id", instance.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}
