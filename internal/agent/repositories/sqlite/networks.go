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

type network struct {
	sqliteBase

	vni              int
	bridgeName       string
	vxlanAdapterName string
}

func (n *network) scan(row scan.Row) error {
	err := row.Scan(
		&n.id,
		&n.version,
		&n.vni,
		&n.bridgeName,
		&n.vxlanAdapterName,
	)

	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapNetwork(n *repositories.Network) *network {
	return &network{
		sqliteBase:       mapBase(n.Base),
		vni:              n.GetVni(),
		bridgeName:       n.GetBridgeName(),
		vxlanAdapterName: n.GetVxlanAdapterName(),
	}
}

func (n *network) Map() *repositories.Network {
	return repositories.NewNetworkFromDB(
		n.vni,
		n.bridgeName,
		n.vxlanAdapterName,
		n.MapBase(),
	)
}

type NetworkRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteNetworkRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *NetworkRepository {
	return &NetworkRepository{
		db:            db,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *NetworkRepository) selectQuery(filter *repositories.NetworkFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"vni",
		"bridge_name",
		"vxlan_adapter_name",
	).From("networks")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasVni() {
		s.Where(s.Equal("vni", filter.GetVni()))
	}

	if filter.HasBridgeName() {
		s.Where(s.Equal("bridge_name", filter.GetBridgeName()))
	}

	if filter.HasVxlanAdapterName() {
		s.Where(s.Equal("vxlan_adapter_name", filter.GetVxlanAdapterName()))
	}

	return s
}

func (r *NetworkRepository) Any(ctx context.Context, filter *repositories.NetworkFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNetworkNotFound) {
		return false, nil
	}

	return true, err
}

func (r *NetworkRepository) FirstOrNil(ctx context.Context, filter *repositories.NetworkFilter) (*repositories.Network, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNetworkNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *NetworkRepository) First(ctx context.Context, filter *repositories.NetworkFilter) (*repositories.Network, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

	n := &network{}
	err := n.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrNetworkNotFound

	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return n.Map(), nil
}

func (r *NetworkRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Network, error) {
	return r.First(ctx, repositories.NewNetworkFilter().WithId(id))
}

func (r *NetworkRepository) Insert(_ context.Context, n *repositories.Network) error {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, n))
	return nil
}

func (r *NetworkRepository) ExecuteInsert(tx *sql.Tx, n *repositories.Network) error {
	mapped := mapNetwork(n)

	s := sqlbuilder.InsertInto("networks")
	s.Cols(
		"id",
		"version",
		"vni",
		"bridge_name",
		"vxlan_adapter_name",
	)
	s.Values(
		mapped.id,
		1,
		mapped.vni,
		mapped.bridgeName,
		mapped.vxlanAdapterName,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	n.SetVersion(1)
	return nil
}
