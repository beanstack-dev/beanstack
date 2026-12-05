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

type microVm struct {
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

func (m *microVm) scan(row scan.Row) error {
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

func mapMicroVm(m *repositories.MicroVm) *microVm {
	networkOrderIds := make([]string, 0, len(m.GetNetworkOrder()))
	for _, id := range m.GetNetworkOrder() {
		networkOrderIds = append(networkOrderIds, id.String())
	}

	networkOrder := strings.Join(networkOrderIds, ",")

	return &microVm{
		sqliteBase:   mapBase(m.Base),
		cpuCount:     m.GetCpuCount(),
		ramBytes:     m.GetRamBytes(),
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

func (m *microVm) Map() *repositories.MicroVm {
	networkOrderParts := strings.Split(m.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(networkOrderParts))
	for _, part := range networkOrderParts {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	return repositories.NewMicroVmFromDB(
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
		types.MicroVmState(m.state),
		repositories.MicroVmPlacementStatus(m.placementStatus),
		m.placementError,
		m.serialNumber,
		m.MapBase(),
	)
}

type MicroVmRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteMicroVmRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *MicroVmRepository {
	return &MicroVmRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *MicroVmRepository) selectQuery(filter *repositories.MicroVmFilter) *sqlbuilder.SelectBuilder {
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

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	return s
}

func (r *MicroVmRepository) Any(ctx context.Context, filter *repositories.MicroVmFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrMicroVmNotFound) {
		return false, nil
	}

	return true, err
}

func (r *MicroVmRepository) FirstOrNil(ctx context.Context, filter *repositories.MicroVmFilter) (*repositories.MicroVm, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrMicroVmNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *MicroVmRepository) First(ctx context.Context, filter *repositories.MicroVmFilter) (*repositories.MicroVm, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	m := &microVm{}

	err := m.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrMicroVmNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return m.Map(), nil
}

func (r *MicroVmRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.MicroVm, error) {
	return r.First(ctx, repositories.NewMicroVmFilter().WithId(id))
}

func (r *MicroVmRepository) List(ctx context.Context, filter *repositories.MicroVmFilter) ([]*repositories.MicroVm, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	rows, err := r.dbFacade.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	defer logging.CloseAndLog(ctx, rows, "query rows")

	vms := make([]*repositories.MicroVm, 0)

	for rows.Next() {
		m := &microVm{}

		err := m.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}

		vms = append(vms, m.Map())
	}

	return vms, nil
}

func (r *MicroVmRepository) Insert(vm *repositories.MicroVm) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, vm))
}

func (r *MicroVmRepository) ExecuteInsert(tx *sql.Tx, microVm *repositories.MicroVm) error {
	mapped := mapMicroVm(microVm)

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

	_, err := tx.ExecContext(context.Background(), query, parms...)
	if err != nil {
		return fmt.Errorf("executing insert: %w", err)
	}

	microVm.SetVersion(1)
	microVm.ClearChanges()

	return nil
}

func (r *MicroVmRepository) Update(vm *repositories.MicroVm) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, vm))
}

func (r *MicroVmRepository) ExecuteUpdate(tx *sql.Tx, microVm *repositories.MicroVm) error {
	if !microVm.HasChanges() {
		return nil
	}

	newVersion := microVm.GetVersion().(int) + 1
	mapped := mapMicroVm(microVm)

	s := sqlbuilder.Update("microvms")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range microVm.GetChanges() {
		switch field {
		case repositories.MicroVmStateChange:
			s.SetMore(s.Assign("state", mapped.state))

		case repositories.MicroVmPlacementStatusChange:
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
		return fmt.Errorf("executing update: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("getting rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return repositories.ErrConcurrentUpdate
	}

	microVm.SetVersion(newVersion)
	microVm.ClearChanges()

	return nil
}

func (r *MicroVmRepository) Delete(vm *repositories.MicroVm) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, vm))
}

func (r *MicroVmRepository) ExecuteDelete(tx *sql.Tx, microVm *repositories.MicroVm) error {
	s := sqlbuilder.DeleteFrom("microvms")
	s.Where(s.Equal("id", microVm.GetId().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}
