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

type vm struct {
	sqliteBase

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	image string

	networkOrder string

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	state string

	placementStatus string
	placementError  *string

	serialNumber string
}

func (i *vm) scan(row scan.Row) error {
	err := row.Scan(
		&i.id,
		&i.version,
		&i.cpuCount,
		&i.ramBytes,
		&i.diskBytes,
		&i.readonlyDisk,
		&i.image,
		&i.networkOrder,
		&i.cloudInitMetaData,
		&i.cloudInitVendorData,
		&i.cloudInitUserData,
		&i.cloudInitNetworkConfig,
		&i.state,
		&i.placementStatus,
		&i.placementError,
		&i.serialNumber,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapVm(i *repositories.Vm) *vm {
	networkOrderIds := make([]string, 0, len(i.GetNetworkOrder()))
	for _, id := range i.GetNetworkOrder() {
		networkOrderIds = append(networkOrderIds, id.String())
	}

	networkOrder := strings.Join(networkOrderIds, ",")

	return &vm{
		sqliteBase:             mapBase(i.Base),
		cpuCount:               i.GetCpuCount(),
		ramBytes:               i.GetRamBytes(),
		diskBytes:              i.GetDiskBytes(),
		readonlyDisk:           i.GetReadonlyDisk(),
		image:                  i.GetImage(),
		networkOrder:           networkOrder,
		cloudInitMetaData:      i.GetCloudInitMetaData(),
		cloudInitVendorData:    i.GetCloudInitVendorData(),
		cloudInitUserData:      i.GetCloudInitUserData(),
		cloudInitNetworkConfig: i.GetCloudInitNetworkConfig(),
		state:                  string(i.GetState()),
		placementStatus:        string(i.GetPlacementStatus()),
		placementError:         i.GetPlacementError(),
		serialNumber:           i.GetSerialNumber(),
	}
}

func (i *vm) Map() *repositories.Vm {
	networkOrderParts := strings.Split(i.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(networkOrderParts))
	for _, part := range networkOrderParts {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	return repositories.NewVmFromDB(
		i.cpuCount,
		i.ramBytes,
		i.diskBytes,
		i.readonlyDisk,
		i.image,
		networkOrder,
		i.cloudInitMetaData,
		i.cloudInitVendorData,
		i.cloudInitUserData,
		i.cloudInitNetworkConfig,
		types.VmState(i.state),
		repositories.VmPlacementStatus(i.placementStatus),
		i.placementError,
		i.serialNumber,
		i.MapBase(),
	)
}

type VmRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteVmRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *VmRepository {
	return &VmRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *VmRepository) selectQuery(filter *repositories.VmFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"image",
		"network_order",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
		"state",
		"placement_status",
		"placement_error",
		"serial_number",
	).From("vms")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	return s
}

func (r *VmRepository) Any(ctx context.Context, filter *repositories.VmFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVmNotFound) {
		return false, nil
	}

	return true, err
}

func (r *VmRepository) FirstOrNil(ctx context.Context, filter *repositories.VmFilter) (*repositories.Vm, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVmNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *VmRepository) First(ctx context.Context, filter *repositories.VmFilter) (*repositories.Vm, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	i := &vm{}

	err := i.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrVmNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return i.Map(), nil
}

func (r *VmRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Vm, error) {
	return r.First(ctx, repositories.NewVmFilter().WithId(id))
}

func (r *VmRepository) List(ctx context.Context, filter *repositories.VmFilter) ([]*repositories.Vm, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	rows, err := r.dbFacade.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	defer logging.CloseAndLog(ctx, rows, "query rows")

	vms := make([]*repositories.Vm, 0)

	for rows.Next() {
		i := &vm{}

		err := i.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}

		vms = append(vms, i.Map())
	}

	return vms, nil
}

func (r *VmRepository) Insert(vm *repositories.Vm) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, vm))
}

func (r *VmRepository) ExecuteInsert(tx *sql.Tx, i *repositories.Vm) error {
	mapped := mapVm(i)

	s := sqlbuilder.InsertInto("vms")
	s.Cols(
		"id",
		"version",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"image",
		"network_order",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
		"state",
		"placement_status",
		"placement_error",
		"serial_number",
	)
	s.Values(
		mapped.id,
		1,
		mapped.cpuCount,
		mapped.ramBytes,
		mapped.diskBytes,
		mapped.readonlyDisk,
		mapped.image,
		mapped.networkOrder,
		mapped.cloudInitMetaData,
		mapped.cloudInitVendorData,
		mapped.cloudInitUserData,
		mapped.cloudInitNetworkConfig,
		mapped.state,
		mapped.placementStatus,
		mapped.placementError,
		mapped.serialNumber,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	i.SetVersion(1)
	i.ClearChanges()

	return nil
}

func (r *VmRepository) Update(vm *repositories.Vm) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, vm))
}

func (r *VmRepository) ExecuteUpdate(tx *sql.Tx, vm *repositories.Vm) error {
	if !vm.HasChanges() {
		return nil
	}

	newVersion := vm.GetVersion().(int) + 1
	mapped := mapVm(vm)

	s := sqlbuilder.Update("vms")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range vm.GetChanges() {
		switch field {
		case repositories.VmStateChange:
			s.SetMore(s.Assign("state", mapped.state))

		case repositories.VmPlacementStatusChange:
			s.SetMore(s.Assign("placement_status", mapped.placementStatus))
			s.SetMore(s.Assign("placement_error", mapped.placementError))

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

	vm.SetVersion(newVersion)
	vm.ClearChanges()

	return nil
}

func (r *VmRepository) Delete(vm *repositories.Vm) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, vm))
}

func (r *VmRepository) ExecuteDelete(tx *sql.Tx, vm *repositories.Vm) error {
	s := sqlbuilder.DeleteFrom("vms")
	s.Where(s.Equal("id", vm.GetId().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}
