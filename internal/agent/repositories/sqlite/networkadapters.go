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

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type networkAdapter struct {
	sqliteBase

	instanceId string
	networkId  string

	adapterName string
	macAddress  string
}

func (a *networkAdapter) scan(row scan.Row) error {
	err := row.Scan(
		&a.id,
		&a.version,
		&a.instanceId,
		&a.networkId,
		&a.adapterName,
		&a.macAddress,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapNetworkAdapter(a *repositories.NetworkAdapter) *networkAdapter {
	return &networkAdapter{
		sqliteBase:  mapBase(a.Base),
		instanceId:  a.GetInstanceId().String(),
		networkId:   a.GetNetworkId().String(),
		adapterName: a.GetAdapterName(),
		macAddress:  a.GetMacAddress(),
	}
}

func (a *networkAdapter) Map() *repositories.NetworkAdapter {
	return repositories.NewNetworkAdapterFromDB(
		uuid.MustParse(a.instanceId),
		uuid.MustParse(a.networkId),
		a.adapterName,
		a.macAddress,
		a.MapBase(),
	)
}

type NetworkAdapterRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteNetworkAdapterRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *NetworkAdapterRepository {
	return &NetworkAdapterRepository{
		db:            db,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *NetworkAdapterRepository) selectQuery(filter *repositories.NetworkAdapterFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"instance_id",
		"network_id",
		"adapter_name",
		"mac_address",
	).From("network_adapters")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasInstanceId() {
		s.Where(s.Equal("instance_id", filter.GetInstanceId()))
	}

	if filter.HasNetworkId() {
		s.Where(s.Equal("network_id", filter.GetNetworkId()))
	}

	return s
}

func (r *NetworkAdapterRepository) Any(ctx context.Context, filter *repositories.NetworkAdapterFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNetworkNotFound) {
		return false, nil
	}

	return true, err
}

func (r *NetworkAdapterRepository) FirstOrNil(ctx context.Context, filter *repositories.NetworkAdapterFilter) (*repositories.NetworkAdapter, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNetworkNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *NetworkAdapterRepository) First(ctx context.Context, filter *repositories.NetworkAdapterFilter) (*repositories.NetworkAdapter, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, params...)

	a := &networkAdapter{}
	err := a.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrNetworkAdapterNotFound

	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return a.Map(), nil
}

func (r *NetworkAdapterRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.NetworkAdapter, error) {
	return r.First(ctx, repositories.NewNetworkAdapterFilter().WithId(id))
}

func (r *NetworkAdapterRepository) Insert(_ context.Context, a *repositories.NetworkAdapter) error {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, a))
	return nil
}

func (r *NetworkAdapterRepository) ExecuteInsert(tx *sql.Tx, a *repositories.NetworkAdapter) error {
	mapped := mapNetworkAdapter(a)

	s := sqlbuilder.InsertInto("network_adapters")
	s.Cols(
		"id",
		"version",
		"instance_id",
		"network_id",
		"adapter_name",
		"mac_address",
	)
	s.Values(
		mapped.id,
		1,
		mapped.instanceId,
		mapped.networkId,
		mapped.adapterName,
		mapped.macAddress,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	a.SetVersion(1)
	return nil
}
