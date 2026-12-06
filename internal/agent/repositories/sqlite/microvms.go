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

type microVM struct {
	sqliteBase

	cpuCount  uint32
	ramBytes  uint64
	diskBytes uint64

	readonlyDisk bool

	image string

	networkOrder string

	kernel string

	initMode string

	cloudInitMetaData      string
	cloudInitVendorData    string
	cloudInitUserData      string
	cloudInitNetworkConfig string

	imageMetadata string

	state string

	placementStatus string
	placementError  *string

	serialNumber string
}

func (m *microVM) scan(row scan.Row) error {
	err := row.Scan(
		&m.id,
		&m.version,
		&m.cpuCount,
		&m.ramBytes,
		&m.diskBytes,
		&m.readonlyDisk,
		&m.image,
		&m.networkOrder,
		&m.kernel,
		&m.initMode,
		&m.cloudInitMetaData,
		&m.cloudInitVendorData,
		&m.cloudInitUserData,
		&m.cloudInitNetworkConfig,
		&m.imageMetadata,
		&m.state,
		&m.placementStatus,
		&m.placementError,
		&m.serialNumber,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapMicroVM(m *repositories.MicroVM) *microVM {
	networkOrderIDs := make([]string, 0, len(m.GetNetworkOrder()))
	for _, id := range m.GetNetworkOrder() {
		networkOrderIDs = append(networkOrderIDs, id.String())
	}

	networkOrder := strings.Join(networkOrderIDs, ",")

	return &microVM{
		sqliteBase:   mapBase(m.Base),
		cpuCount:     m.GetCPUCount(),
		ramBytes:     m.GetRAMBytes(),
		diskBytes:    m.GetDiskBytes(),
		readonlyDisk: m.GetReadonlyDisk(),
		image:        m.GetImage(),
		networkOrder: networkOrder,
		kernel:       m.GetKernel(),
		initMode:     string(m.GetInitMode()),

		cloudInitMetaData:      m.GetCloudInitMetaData(),
		cloudInitVendorData:    m.GetCloudInitVendorData(),
		cloudInitUserData:      m.GetCloudInitUserData(),
		cloudInitNetworkConfig: m.GetCloudInitNetworkConfig(),

		imageMetadata: m.GetImageMetadata(),

		state:           string(m.GetState()),
		placementStatus: string(m.GetPlacementStatus()),
		placementError:  m.GetPlacementError(),
		serialNumber:    m.GetSerialNumber(),
	}
}

func (m *microVM) Map() *repositories.MicroVM {
	networkOrderParts := strings.Split(m.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(networkOrderParts))
	for _, part := range networkOrderParts {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	return repositories.NewMicroVMFromDB(
		m.cpuCount,
		m.ramBytes,
		m.diskBytes,
		m.readonlyDisk,
		m.image,
		networkOrder,
		m.kernel,
		repositories.InitMode(m.initMode),
		m.cloudInitMetaData,
		m.cloudInitVendorData,
		m.cloudInitUserData,
		m.cloudInitNetworkConfig,
		m.imageMetadata,
		types.MicroVMState(m.state),
		repositories.MicroVMPlacementStatus(m.placementStatus),
		m.placementError,
		m.serialNumber,
		m.MapBase(),
	)
}

type MicroVMRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteMicroVMRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *MicroVMRepository {
	return &MicroVMRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *MicroVMRepository) selectQuery(filter *repositories.MicroVMFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"image",
		"network_order",
		"kernel",
		"init_mode",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
		"image_metadata",
		"state",
		"placement_status",
		"placement_error",
		"serial_number",
	).From("microvms")

	if filter.HasID() {
		s.Where(s.Equal("id", filter.GetID()))
	}

	return s
}

func (r *MicroVMRepository) Any(ctx context.Context, filter *repositories.MicroVMFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrMicroVMNotFound) {
		return false, nil
	}

	return true, err
}

func (r *MicroVMRepository) FirstOrNil(ctx context.Context, filter *repositories.MicroVMFilter) (*repositories.MicroVM, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrMicroVMNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *MicroVMRepository) First(ctx context.Context, filter *repositories.MicroVMFilter) (*repositories.MicroVM, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	m := &microVM{}

	err := m.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrMicroVMNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return m.Map(), nil
}

func (r *MicroVMRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.MicroVM, error) {
	return r.First(ctx, repositories.NewMicroVMFilter().WithID(id))
}

func (r *MicroVMRepository) List(ctx context.Context, filter *repositories.MicroVMFilter) ([]*repositories.MicroVM, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	rows, err := r.dbFacade.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	defer logging.CloseAndLog(ctx, rows, "query rows")

	vms := make([]*repositories.MicroVM, 0)

	for rows.Next() {
		m := &microVM{}

		err := m.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}

		vms = append(vms, m.Map())
	}

	return vms, nil
}

func (r *MicroVMRepository) Insert(vm *repositories.MicroVM) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, vm))
}

func (r *MicroVMRepository) ExecuteInsert(ctx context.Context, tx *sql.Tx, microVM *repositories.MicroVM) error {
	mapped := mapMicroVM(microVM)

	s := sqlbuilder.InsertInto("microvms")
	s.Cols(
		"id",
		"version",
		"cpu_count",
		"ram_bytes",
		"disk_bytes",
		"readonly_disk",
		"image",
		"network_order",
		"kernel",
		"init_mode",
		"cloud_init_meta_data",
		"cloud_init_vendor_data",
		"cloud_init_user_data",
		"cloud_init_network_config",
		"image_metadata",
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
		mapped.kernel,
		mapped.initMode,
		mapped.cloudInitMetaData,
		mapped.cloudInitVendorData,
		mapped.cloudInitUserData,
		mapped.cloudInitNetworkConfig,
		mapped.imageMetadata,
		mapped.state,
		mapped.placementStatus,
		mapped.placementError,
		mapped.serialNumber,
	)

	query, parms := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(ctx, query, parms...)
	if err != nil {
		return fmt.Errorf("executing insert: %w", err)
	}

	microVM.SetVersion(1)
	microVM.ClearChanges()

	return nil
}

func (r *MicroVMRepository) Update(vm *repositories.MicroVM) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, vm))
}

func (r *MicroVMRepository) ExecuteUpdate(ctx context.Context, tx *sql.Tx, microVM *repositories.MicroVM) error {
	if !microVM.HasChanges() {
		return nil
	}

	newVersion := microVM.GetVersion().(int) + 1
	mapped := mapMicroVM(microVM)

	s := sqlbuilder.Update("microvms")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range microVM.GetChanges() {
		switch field {
		case repositories.MicroVMStateChange:
			s.SetMore(s.Assign("state", mapped.state))

		case repositories.MicroVMPlacementStatusChange:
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
		return fmt.Errorf("executing update: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("getting rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return repositories.ErrConcurrentUpdate
	}

	microVM.SetVersion(newVersion)
	microVM.ClearChanges()

	return nil
}

func (r *MicroVMRepository) Delete(vm *repositories.MicroVM) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, vm))
}

func (r *MicroVMRepository) ExecuteDelete(ctx context.Context, tx *sql.Tx, microVM *repositories.MicroVM) error {
	s := sqlbuilder.DeleteFrom("microvms")
	s.Where(s.Equal("id", microVM.GetID().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(ctx, query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}
