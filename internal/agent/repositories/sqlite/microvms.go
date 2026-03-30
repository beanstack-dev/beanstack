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

	imageUrl  string
	imageHash string

	networkOrder string

	kernel string

	state string
}

func (m *microVm) scan(row scan.Row) error {
	err := row.Scan(
		&m.id,
		&m.version,
		&m.cpuCount,
		&m.ramBytes,
		&m.diskBytes,
		&m.readonlyDisk,
		&m.imageUrl,
		&m.imageHash,
		&m.networkOrder,
		&m.kernel,
		&m.state,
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
		imageUrl:     m.GetImageUrl(),
		imageHash:    m.GetImageHash(),
		networkOrder: networkOrder,
		kernel:       m.GetKernel(),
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
		m.imageUrl,
		m.imageHash,
		networkOrder,
		m.kernel,
		types.MicroVmState(m.state),
		m.MapBase(),
	)
}

type MicroVmRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteMicroVmRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *MicroVmRepository {
	return &MicroVmRepository{
		db:            db,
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
		"image_url",
		"image_hash",
		"network_order",
		"kernel",
		"state",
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
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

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
	logging.Logger.Debugf("executing query: %s", query)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer rows.Close()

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
		"image_url",
		"image_hash",
		"network_order",
		"kernel",
		"state",
	)
	s.Values(
		mapped.id,
		1,
		mapped.cpuCount,
		mapped.ramBytes,
		mapped.diskBytes,
		mapped.readonlyDisk,
		mapped.imageUrl,
		mapped.imageHash,
		mapped.networkOrder,
		mapped.kernel,
		mapped.state,
	)

	query, parms := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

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
	s.Where(s.Equal("id", microVm.GetId()))

	for _, field := range microVm.GetChanges() {
		switch field {
		case repositories.MicroVmStateChange:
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
		return fmt.Errorf("executing update: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("getting rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("no rows affected by update")
	}

	microVm.SetVersion(newVersion)
	microVm.ClearChanges()
	return nil
}
