package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"beanstack/internal/utils/change"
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

	imageUrl  string
	imageHash string

	networkOrder string

	hostname string

	userUid uint32
	userGid uint32

	processArgs            string
	processCwd             string
	processEnv             string
	processTerminal        bool
	processNoNewPrivileges bool

	state string
}

func (c *container) scan(row scan.Row) error {
	err := row.Scan(
		&c.id,
		&c.version,
		&c.cpuQuotaUs,
		&c.cpuPeriodUs,
		&c.memoryLimitBytes,
		&c.readonlyRoot,
		&c.imageUrl,
		&c.imageHash,
		&c.networkOrder,
		&c.hostname,
		&c.userUid,
		&c.userGid,
		&c.processArgs,
		&c.processCwd,
		&c.processEnv,
		&c.processTerminal,
		&c.processNoNewPrivileges,
		&c.state,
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

	processArgs, err := json.Marshal(c.GetProcess().GetArgs())
	if err != nil {
		panic(err)
	}

	processEnv, err := json.Marshal(c.GetProcess().GetEnv())
	if err != nil {
		panic(err)
	}

	return &container{
		sqliteBase:             mapBase(c.Base),
		cpuQuotaUs:             c.GetCpuQuotaUs(),
		cpuPeriodUs:            c.GetCpuPeriodUs(),
		memoryLimitBytes:       c.GetMemoryLimitBytes(),
		readonlyRoot:           c.GetReadonlyRoot(),
		imageUrl:               c.GetImageUrl(),
		imageHash:              c.GetImageHash(),
		networkOrder:           networkOrder,
		hostname:               c.GetHostName(),
		userUid:                c.GetUser().GetUid(),
		userGid:                c.GetUser().GetGid(),
		processArgs:            string(processArgs),
		processCwd:             c.GetProcess().GetCwd(),
		processEnv:             string(processEnv),
		processTerminal:        c.GetProcess().GetTerminal(),
		processNoNewPrivileges: c.GetProcess().GetNoNewPrivileges(),
		state:                  string(c.GetState()),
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

	processArgs := make([]string, 0)
	err := json.Unmarshal([]byte(c.processArgs), &processArgs)
	if err != nil {
		panic(err)
	}

	processEnv := make(map[string]string)
	err = json.Unmarshal([]byte(c.processEnv), &processEnv)
	if err != nil {
		panic(err)
	}

	return repositories.NewContainerFromDB(
		c.cpuQuotaUs,
		c.cpuPeriodUs,
		c.memoryLimitBytes,
		c.readonlyRoot,
		c.imageUrl,
		c.imageHash,
		networkOrder,
		c.hostname,
		repositories.NewContainerUser(c.userUid, c.userGid),
		repositories.NewContainerProcess(processArgs, c.processCwd, processEnv, c.processTerminal, c.processNoNewPrivileges),
		types.ContainerState(c.state),
		c.MapBase(),
	)
}

type ContainerRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteContainerRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *ContainerRepository {
	return &ContainerRepository{
		db:            db,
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
		"image_url",
		"image_hash",
		"network_order",
		"hostname",
		"user_uid",
		"user_gid",
		"process_args",
		"process_cwd",
		"process_env",
		"process_terminal",
		"process_no_new_privileges",
		"state",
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
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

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
	logging.Logger.Debugf("executing query: %s", query)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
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
		"image_url",
		"image_hash",
		"network_order",
		"hostname",
		"user_uid",
		"user_gid",
		"process_args",
		"process_cwd",
		"process_env",
		"process_terminal",
		"process_no_new_privileges",
		"state",
	)
	s.Values(
		mapped.id,
		1,
		mapped.cpuQuotaUs,
		mapped.cpuPeriodUs,
		mapped.memoryLimitBytes,
		mapped.readonlyRoot,
		mapped.imageUrl,
		mapped.imageHash,
		mapped.networkOrder,
		mapped.hostname,
		mapped.userUid,
		mapped.userGid,
		mapped.processArgs,
		mapped.processCwd,
		mapped.processEnv,
		mapped.processTerminal,
		mapped.processNoNewPrivileges,
		mapped.state,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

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

	c.SetVersion(newVersion)
	c.ClearChanges()
	return nil
}
