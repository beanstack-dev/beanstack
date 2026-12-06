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

func mapVM(i *repositories.VM) *vm {
	networkOrderIDs := make([]string, 0, len(i.GetNetworkOrder()))
	for _, id := range i.GetNetworkOrder() {
		networkOrderIDs = append(networkOrderIDs, id.String())
	}

	networkOrder := strings.Join(networkOrderIDs, ",")

	return &vm{
		sqliteBase:             mapBase(i.Base),
		cpuCount:               i.GetCPUCount(),
		ramBytes:               i.GetRAMBytes(),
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

func (i *vm) Map() *repositories.VM {
	networkOrderParts := strings.Split(i.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(networkOrderParts))
	for _, part := range networkOrderParts {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	return repositories.NewVMFromDB(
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
		types.VMState(i.state),
		repositories.VMPlacementStatus(i.placementStatus),
		i.placementError,
		i.serialNumber,
		i.MapBase(),
	)
}

type VMRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteVMRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *VMRepository {
	return &VMRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *VMRepository) selectQuery(filter *repositories.VMFilter) *sqlbuilder.SelectBuilder {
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

	if filter.HasID() {
		s.Where(s.Equal("id", filter.GetID()))
	}

	return s
}

func (r *VMRepository) Any(ctx context.Context, filter *repositories.VMFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVMNotFound) {
		return false, nil
	}

	return true, err
}

func (r *VMRepository) FirstOrNil(ctx context.Context, filter *repositories.VMFilter) (*repositories.VM, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVMNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *VMRepository) First(ctx context.Context, filter *repositories.VMFilter) (*repositories.VM, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	i := &vm{}

	err := i.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrVMNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return i.Map(), nil
}

func (r *VMRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.VM, error) {
	return r.First(ctx, repositories.NewVMFilter().WithID(id))
}

func (r *VMRepository) List(ctx context.Context, filter *repositories.VMFilter) ([]*repositories.VM, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	rows, err := r.dbFacade.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	defer logging.CloseAndLog(ctx, rows, "query rows")

	vms := make([]*repositories.VM, 0)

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

func (r *VMRepository) Insert(vm *repositories.VM) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, vm))
}

func (r *VMRepository) ExecuteInsert(ctx context.Context, tx *sql.Tx, i *repositories.VM) error {
	mapped := mapVM(i)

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

	_, err := tx.ExecContext(ctx, query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	i.SetVersion(1)
	i.ClearChanges()

	return nil
}

func (r *VMRepository) Update(vm *repositories.VM) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, vm))
}

func (r *VMRepository) ExecuteUpdate(ctx context.Context, tx *sql.Tx, vm *repositories.VM) error {
	if !vm.HasChanges() {
		return nil
	}

	newVersion := vm.GetVersion().(int) + 1
	mapped := mapVM(vm)

	s := sqlbuilder.Update("vms")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range vm.GetChanges() {
		switch field {
		case repositories.VMStateChange:
			s.SetMore(s.Assign("state", mapped.state))

		case repositories.VMPlacementStatusChange:
			s.SetMore(s.Assign("placement_status", mapped.placementStatus))
			s.SetMore(s.Assign("placement_error", mapped.placementError))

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

	vm.SetVersion(newVersion)
	vm.ClearChanges()

	return nil
}

func (r *VMRepository) Delete(vm *repositories.VM) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, vm))
}

func (r *VMRepository) ExecuteDelete(ctx context.Context, tx *sql.Tx, vm *repositories.VM) error {
	s := sqlbuilder.DeleteFrom("vms")
	s.Where(s.Equal("id", vm.GetID().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(ctx, query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}
