package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
)

type config struct {
	sqliteBase
	controlplaneAddress string
	vxlanPort           uint32
	vxlanSourceAddress  string
}

func (c *config) scan(row scan.Row) error {
	err := row.Scan(
		&c.id,
		&c.controlplaneAddress,
		&c.vxlanPort,
		&c.vxlanSourceAddress,
	)

	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return err
}

func mapConfig(entity *repositories.Config) *config {
	return &config{
		sqliteBase:          mapBase(entity.Base),
		controlplaneAddress: entity.GetControlplaneAddress(),
		vxlanPort:           entity.GetVxlanPort(),
		vxlanSourceAddress:  entity.GetVxlanSourceAddress(),
	}
}

func (c *config) Map() *repositories.Config {
	return repositories.NewConfigFromDB(
		c.controlplaneAddress,
		c.vxlanPort,
		c.vxlanSourceAddress,
		c.sqliteBase.MapBase(),
	)
}

type ConfigRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteConfigRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *ConfigRepository {
	return &ConfigRepository{
		db:            db,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *ConfigRepository) selectQuery(_ *repositories.ConfigFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"controlplane_address",
		"vxlan_port",
		"vxlan_source_addr",
	).From("config")

	return s
}

func (r *ConfigRepository) Any(ctx context.Context, filter *repositories.ConfigFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrConfigNotFound) {
		return false, nil
	}

	return true, err
}

func (r *ConfigRepository) FirstOrNil(ctx context.Context, filter *repositories.ConfigFilter) (*repositories.Config, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrConfigNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *ConfigRepository) First(ctx context.Context, filter *repositories.ConfigFilter) (*repositories.Config, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

	c := &config{}
	err := c.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrConfigNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return c.Map(), nil
}

func (r *ConfigRepository) Insert(c *repositories.Config) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, c))
}

func (r *ConfigRepository) ExecuteInsert(tx *sql.Tx, c *repositories.Config) error {
	mapped := mapConfig(c)

	s := sqlbuilder.InsertInto("config")
	s.Cols(
		"id",
		"version",
		"controlplane_address",
		"vxlan_port",
		"vxlan_source_addr",
	)
	s.Values(
		mapped.id,
		1,
		mapped.controlplaneAddress,
		mapped.vxlanPort,
		mapped.vxlanSourceAddress,
	)

	query, params := s.Build()
	logging.Logger.Debugf("executing query: %s", query)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing insert: %w", err)
	}

	c.SetVersion(1)
	c.ClearChanges()
	return nil
}

func (r *ConfigRepository) Update(c *repositories.Config) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, c))
}

func (r *ConfigRepository) ExecuteUpdate(tx *sql.Tx, c *repositories.Config) error {
	if !c.HasChanges() {
		return nil
	}

	newVersion := c.GetVersion().(int) + 1
	mapped := mapConfig(c)

	s := sqlbuilder.Update("config")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range c.GetChanges() {
		switch field {
		case repositories.ConfigControlplaneAddressChange:
			s.SetMore(s.Assign("controlplane_address", mapped.controlplaneAddress))

		case repositories.ConfigVxlanPortChange:
			s.SetMore(s.Assign("vxlan_port", mapped.vxlanPort))

		case repositories.ConfigVxlanSourceAddressChange:
			s.SetMore(s.Assign("vxlan_source_addr", mapped.vxlanSourceAddress))

		default:
			return fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", newVersion))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.Build()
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
		return repositories.ErrConcurrentUpdate
	}

	c.SetVersion(newVersion)
	c.ClearChanges()
	return nil
}
