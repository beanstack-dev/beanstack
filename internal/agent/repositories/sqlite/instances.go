package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type instance struct {
	sqliteBase

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	imageUrl  string
	imageHash string

	networkOrder string

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	state string
}

func (i *instance) scan(row scan.Row) error {
	err := row.Scan(
		&i.id,
		&i.version,
		&i.cpuCount,
		&i.ramBytes,
		&i.diskBytes,
		&i.imageUrl,
		&i.imageHash,
		&i.networkOrder,
		&i.cloudInitMetaData,
		&i.cloudInitVendorData,
		&i.cloudInitUserData,
		&i.cloudInitNetworkConfig,
		&i.state,
	)

	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapInstance(i *repositories.Instance) *instance {
	networkOrderIds := make([]string, 0, len(i.GetNetworkOrder()))
	for _, id := range i.GetNetworkOrder() {
		networkOrderIds = append(networkOrderIds, id.String())
	}

	networkOrder := strings.Join(networkOrderIds, ",")

	return &instance{
		sqliteBase:             mapBase(i.Base),
		cpuCount:               i.GetCpuCount(),
		ramBytes:               i.GetRamBytes(),
		diskBytes:              i.GetDiskBytes(),
		imageUrl:               i.GetImageUrl(),
		imageHash:              i.GetImageHash(),
		networkOrder:           networkOrder,
		cloudInitMetaData:      i.GetCloudInitMetaData(),
		cloudInitVendorData:    i.GetCloudInitVendorData(),
		cloudInitUserData:      i.GetCloudInitUserData(),
		cloudInitNetworkConfig: i.GetCloudInitNetworkConfig(),
		state:                  string(i.GetState()),
	}
}

func (i *instance) Map() *repositories.Instance {
	networkOrderParts := strings.Split(i.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(networkOrderParts))
	for _, part := range networkOrderParts {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	return repositories.NewInstanceFromDB(
		i.cpuCount,
		i.ramBytes,
		i.diskBytes,
		i.imageUrl,
		i.imageHash,
		networkOrder,
		i.cloudInitMetaData,
		i.cloudInitVendorData,
		i.cloudInitUserData,
		i.cloudInitNetworkConfig,
		types.InstanceState(i.state),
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
		"image_url",
		"image_hash",
		"network_order",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
		"state",
	).From("instances")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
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

func (r *InstanceRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Instance, error) {
	return r.First(ctx, repositories.NewInstanceFilter().WithId(id))
}

func (r *InstanceRepository) List(ctx context.Context, filter *repositories.InstanceFilter) ([]*repositories.Instance, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	defer rows.Close()

	instances := make([]*repositories.Instance, 0)
	for rows.Next() {
		i := &instance{}
		err := i.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		instances = append(instances, i.Map())
	}

	return instances, nil
}

func (r *InstanceRepository) Insert(instance *repositories.Instance) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, instance))
}

func (r *InstanceRepository) ExecuteInsert(tx *sql.Tx, i *repositories.Instance) error {
	mapped := mapInstance(i)

	s := sqlbuilder.InsertInto("instances")
	s.Cols(
		"id",
		"version",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"image_url",
		"image_hash",
		"network_order",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
		"state",
	)
	s.Values(
		mapped.id,
		1,
		mapped.cpuCount,
		mapped.ramBytes,
		mapped.diskBytes,
		mapped.imageUrl,
		mapped.imageHash,
		mapped.networkOrder,
		mapped.cloudInitMetaData,
		mapped.cloudInitVendorData,
		mapped.cloudInitUserData,
		mapped.cloudInitNetworkConfig,
		mapped.state,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	i.SetVersion(1)
	i.ClearChanges()
	return nil
}

func (r *InstanceRepository) Update(instance *repositories.Instance) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, instance))
}

func (r *InstanceRepository) ExecuteUpdate(tx *sql.Tx, instance *repositories.Instance) error {
	if !instance.HasChanges() {
		return nil
	}

	newVersion := instance.GetVersion().(int) + 1
	mapped := mapInstance(instance)

	s := sqlbuilder.Update("instances")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range instance.GetChanges() {
		switch field {
		case repositories.InstanceStateChange:
			s.SetMore(s.Assign("state", mapped.state))

		default:
			return fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", newVersion))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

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

	instance.SetVersion(newVersion)
	instance.ClearChanges()
	return nil
}
