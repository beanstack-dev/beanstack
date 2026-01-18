package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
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

	name string

	nodeId            string
	reservationStatus string

	imageUrl  string
	imageHash string

	nodePool        string
	arch            string
	schedulingGroup string

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	networkOrder string

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string
}

func scanInstance(values []any) (*instance, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	name := values[idx.Next()].(string)

	nodeId := values[idx.Next()].(string)
	reservationStatus := values[idx.Next()].(string)

	imageUrl := values[idx.Next()]
	imageHash := values[idx.Next()]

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

	cloudInitMetaData := values[idx.Next()].(string)
	cloudInitVendorData := values[idx.Next()].(string)
	cloudInitUserData := values[idx.Next()].(string)
	cloudInitNetworkConfig := values[idx.Next()].(string)

	return &instance{
		base: base{
			id:      id,
			version: int(version),
		},
		name:                   name,
		imageUrl:               imageUrl.(string),
		imageHash:              imageHash.(string),
		nodeId:                 nodeId,
		reservationStatus:      reservationStatus,
		nodePool:               nodePool,
		arch:                   arch,
		schedulingGroup:        schedulingGroup,
		cpuCount:               uint32(cpuCount),
		ramBytes:               uint64(ramBytes),
		diskBytes:              uint64(diskBytes),
		readonlyDisk:           readonlyDisk,
		networkOrder:           networkOrder,
		cloudInitMetaData:      cloudInitMetaData,
		cloudInitVendorData:    cloudInitVendorData,
		cloudInitUserData:      cloudInitUserData,
		cloudInitNetworkConfig: cloudInitNetworkConfig,
	}, nil
}

func mapInstance(i *repositories.Instance) *instance {
	networkOrderIds := make([]string, 0, len(i.GetNetworkOrder()))
	for _, id := range i.GetNetworkOrder() {
		networkOrderIds = append(networkOrderIds, id.String())
	}

	networkOrder := strings.Join(networkOrderIds, ",")

	return &instance{
		base:                   mapBase(i.Base),
		name:                   i.GetName(),
		nodeId:                 i.GetNodeId().String(),
		reservationStatus:      i.GetReservationStatus(),
		imageUrl:               i.GetImageUrl(),
		imageHash:              i.GetImageHash(),
		nodePool:               i.GetNodePool(),
		arch:                   i.GetArch(),
		schedulingGroup:        i.GetSchedulingGroup(),
		cpuCount:               i.GetCpuCount(),
		ramBytes:               i.GetRamBytes(),
		diskBytes:              i.GetDiskBytes(),
		readonlyDisk:           i.GetReadonlyDisk(),
		networkOrder:           networkOrder,
		cloudInitMetaData:      i.GetCloudInitMetaData(),
		cloudInitVendorData:    i.GetCloudInitVendorData(),
		cloudInitUserData:      i.GetCloudInitUserData(),
		cloudInitNetworkConfig: i.GetCloudInitNetworkConfig(),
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

	return repositories.NewInstanceFromDb(
		i.name,
		uuid.MustParse(i.nodeId),
		i.reservationStatus,
		i.imageUrl,
		i.imageHash,
		i.nodePool,
		i.arch,
		i.schedulingGroup,
		i.cpuCount,
		i.ramBytes,
		i.diskBytes,
		i.readonlyDisk,
		networkOrder,
		i.cloudInitMetaData,
		i.cloudInitVendorData,
		i.cloudInitUserData,
		i.cloudInitNetworkConfig,
		i.MapBase(),
	)
}

type InstanceRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteInstanceRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *InstanceRepository {
	return &InstanceRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *InstanceRepository) selectQuery(filter *repositories.InstanceFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"name",
		"node_id",
		"reservation_status",
		"image_url",
		"image_hash",
		"node_pool",
		"arch",
		"scheduling_group",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"network_order",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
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
		"name",
		"node_id",
		"reservation_status",
		"image_url",
		"image_hash",
		"node_pool",
		"arch",
		"scheduling_group",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"network_order",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
	)
	s.Values(
		mapped.id,
		1,
		mapped.name,
		mapped.nodeId,
		mapped.reservationStatus,
		mapped.imageUrl,
		mapped.imageHash,
		mapped.nodePool,
		mapped.arch,
		mapped.schedulingGroup,
		mapped.cpuCount,
		mapped.ramBytes,
		mapped.diskBytes,
		mapped.readonlyDisk,
		mapped.networkOrder,
		mapped.cloudInitMetaData,
		mapped.cloudInitVendorData,
		mapped.cloudInitUserData,
		mapped.cloudInitNetworkConfig,
	)

	query, parms := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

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

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", mapped.version+1))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	instance.SetVersion(mapped.version + 1)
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
	s := sqlbuilder.DeleteFrom("isntances")
	s.Where(s.Equal("id", instance.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}
