package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type container struct {
	sqliteBase

	cpuQuotaUs       uint32
	cpuPeriodUs      uint32
	memoryLimitBytes uint64

	readonlyRoot bool

	image         string
	imageMetadata string

	networkOrder string

	hostname string
	user     *string
	process  *string

	state string

	placementStatus string
	placementError  *string

	serialNumber string
}

func (c *container) scan(row scan.Row) error {
	err := row.Scan(
		&c.id,
		&c.version,
		&c.cpuQuotaUs,
		&c.cpuPeriodUs,
		&c.memoryLimitBytes,
		&c.readonlyRoot,
		&c.image,
		&c.imageMetadata,
		&c.networkOrder,
		&c.hostname,
		&c.user,
		&c.process,
		&c.state,
		&c.placementStatus,
		&c.placementError,
		&c.serialNumber,
	)

	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapContainer(c *repositories.Container) *container {
	networkOrderIds := make([]string, 0, len(c.GetNetworkOrder()))
	for _, id := range c.GetNetworkOrder() {
		networkOrderIds = append(networkOrderIds, id.String())
	}

	networkOrder := strings.Join(networkOrderIds, ",")

	var userJson *string
	if c.GetUser() != nil {
		userJsonBytes, _ := json.Marshal(c.GetUser())
		userJson = pointer.To(string(userJsonBytes))
	}

	var processJson *string
	if c.GetProcess() != nil {
		processJsonBytes, _ := json.Marshal(c.GetProcess())
		processJson = pointer.To(string(processJsonBytes))
	}

	return &container{
		sqliteBase:       mapBase(c.Base),
		cpuQuotaUs:       c.GetCpuQuotaUs(),
		cpuPeriodUs:      c.GetCpuPeriodUs(),
		memoryLimitBytes: c.GetMemoryLimitBytes(),
		readonlyRoot:     c.GetReadonlyRoot(),
		image:            c.GetImage(),
		imageMetadata:    c.GetImageMetadata(),
		networkOrder:     networkOrder,
		hostname:         c.GetHostName(),
		user:             userJson,
		process:          processJson,
		state:            string(c.GetState()),
		placementStatus:  string(c.GetPlacementStatus()),
		placementError:   c.GetPlacementError(),
		serialNumber:     c.GetSerialNumber(),
	}
}

func (c *container) Map() *repositories.Container {
	networkOrderParts := strings.Split(c.networkOrder, ",")

	networkOrder := make([]uuid.UUID, 0, len(networkOrderParts))
	for _, part := range networkOrderParts {
		if part == "" {
			continue
		}

		networkOrder = append(networkOrder, uuid.MustParse(part))
	}

	var process *repositories.ContainerProcess
	if c.process != nil {
		_ = json.Unmarshal([]byte(*c.process), &process)
	}

	var user *repositories.ContainerUser
	if c.user != nil {
		_ = json.Unmarshal([]byte(*c.user), &user)
	}

	return repositories.NewContainerFromDB(
		c.cpuQuotaUs,
		c.cpuPeriodUs,
		c.memoryLimitBytes,
		c.readonlyRoot,
		c.image,
		c.imageMetadata,
		networkOrder,
		c.hostname,
		user,
		process,
		types.ContainerState(c.state),
		repositories.ContainerPlacementStatus(c.placementStatus),
		c.placementError,
		c.serialNumber,
		c.MapBase(),
	)
}

type ContainerRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteContainerRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *ContainerRepository {
	return &ContainerRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *ContainerRepository) selectQuery(filter *repositories.ContainerFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"cpu_quota_us",
		"cpu_period_us",
		"memory_limit_bytes",
		"readonly_root",
		"image",
		"image_metadata",
		"network_order",
		"hostname",
		"user_json",
		"process_json",
		"state",
		"placement_status",
		"placement_error",
		"serial_number",
	).From("containers")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	return s
}

func (r *ContainerRepository) Any(ctx context.Context, filter *repositories.ContainerFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrContainerNotFound) {
		return false, nil
	}

	return true, err
}

func (r *ContainerRepository) FirstOrNil(ctx context.Context, filter *repositories.ContainerFilter) (*repositories.Container, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrContainerNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *ContainerRepository) First(ctx context.Context, filter *repositories.ContainerFilter) (*repositories.Container, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

	c := &container{}
	err := c.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrContainerNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return c.Map(), nil
}

func (r *ContainerRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Container, error) {
	return r.First(ctx, repositories.NewContainerFilter().WithId(id))
}

func (r *ContainerRepository) List(ctx context.Context, filter *repositories.ContainerFilter) ([]*repositories.Container, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	rows, err := r.dbFacade.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer rows.Close()

	containers := make([]*repositories.Container, 0)
	for rows.Next() {
		c := &container{}
		err := c.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		containers = append(containers, c.Map())
	}

	return containers, nil
}

func (r *ContainerRepository) Insert(c *repositories.Container) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, c))
}

func (r *ContainerRepository) ExecuteInsert(tx *sql.Tx, c *repositories.Container) error {
	mapped := mapContainer(c)

	s := sqlbuilder.InsertInto("containers")
	s.Cols(
		"id",
		"version",
		"cpu_quota_us",
		"cpu_period_us",
		"memory_limit_bytes",
		"readonly_root",
		"image",
		"image_metadata",
		"network_order",
		"hostname",
		"user_json",
		"process_json",
		"state",
		"placement_status",
		"placement_error",
		"serial_number",
	)
	s.Values(
		mapped.id,
		1,
		mapped.cpuQuotaUs,
		mapped.cpuPeriodUs,
		mapped.memoryLimitBytes,
		mapped.readonlyRoot,
		mapped.image,
		mapped.imageMetadata,
		mapped.networkOrder,
		mapped.hostname,
		mapped.user,
		mapped.process,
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

	c.SetVersion(1)
	c.ClearChanges()
	return nil
}

func (r *ContainerRepository) Update(c *repositories.Container) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, c))
}

func (r *ContainerRepository) ExecuteUpdate(tx *sql.Tx, c *repositories.Container) error {
	if !c.HasChanges() {
		return nil
	}

	newVersion := c.GetVersion().(int) + 1
	mapped := mapContainer(c)

	s := sqlbuilder.Update("containers")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range c.GetChanges() {
		switch field {
		case repositories.ContainerStatusChange:
			s.SetMore(s.Assign("state", mapped.state))

		case repositories.ContainerPlacementStatusChange:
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

	c.SetVersion(newVersion)
	c.ClearChanges()
	return nil
}

func (r *ContainerRepository) Delete(c *repositories.Container) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, c))
}

func (r *ContainerRepository) ExecuteDelete(tx *sql.Tx, c *repositories.Container) error {
	s := sqlbuilder.DeleteFrom("containers")
	s.Where(s.Equal("id", c.GetId().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}
