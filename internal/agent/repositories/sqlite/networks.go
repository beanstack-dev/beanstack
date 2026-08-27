package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type network struct {
	sqliteBase

	kind    string
	details string

	natEnabled      bool
	subnet          string
	ipamMode        string
}

func (n *network) scan(row scan.Row) error {
	err := row.Scan(
		&n.id,
		&n.version,
		&n.kind,
		&n.details,
		&n.natEnabled,
		&n.subnet,
		&n.ipamMode,
	)

	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapNetwork(n *repositories.Network) *network {
	detailsJson, err := json.Marshal(n.GetDetails())
	if err != nil {
		logging.Logger.Panicf("failed to marshal network details: %s", err)
	}

	return &network{
		sqliteBase:      mapBase(n.Base),
		kind:            string(n.GetKind()),
		details:         string(detailsJson),
		natEnabled:      n.GetNatEnabled(),
		subnet:          n.GetSubnet(),
		ipamMode:        string(n.GetIpamMode()),
	}
}

func (n *network) Map() *repositories.Network {
	var details repositories.NetworkDetails
	switch repositories.NetworkKind(n.kind) {
	case repositories.NetworkKindVlan:
		var vlanDetails repositories.VlanDetails
		err := json.Unmarshal([]byte(n.details), &vlanDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vlan details: %s", err)
		}
		details = &vlanDetails

	case repositories.NetworkKindVxlan:
		var vxlanDetails repositories.VxlanDetails
		err := json.Unmarshal([]byte(n.details), &vxlanDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vxlan details: %s", err)
		}
		details = &vxlanDetails

	default:
		logging.Logger.Panicf("unknown network kind: %s", n.kind)
	}

	return repositories.NewNetworkFromDB(
		details,
		n.natEnabled,
		n.subnet,
		repositories.IpamMode(n.ipamMode),
		n.MapBase(),
	)
}

type NetworkRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteNetworkRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *NetworkRepository {
	return &NetworkRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *NetworkRepository) selectQuery(filter *repositories.NetworkFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"kind",
		"details",
		"nat_enabled",
		"subnet",
		"ipam_mode",
	).From("networks")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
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

	row := r.dbFacade.QueryRowContext(ctx, query, args...)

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

func (r *NetworkRepository) Insert(n *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, n))
}

func (r *NetworkRepository) Delete(n *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, n))
}

func (r *NetworkRepository) ExecuteDelete(tx *sql.Tx, n *repositories.Network) error {
	s := sqlbuilder.DeleteFrom("networks")
	s.Where(s.Equal("id", n.GetId().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}

func (r *NetworkRepository) ExecuteInsert(tx *sql.Tx, n *repositories.Network) error {
	mapped := mapNetwork(n)

	s := sqlbuilder.InsertInto("networks")
	s.Cols(
		"id",
		"version",
		"kind",
		"details",
		"nat_enabled",
		"subnet",
		"ipam_mode",
	)
	s.Values(
		mapped.id,
		1,
		mapped.kind,
		mapped.details,
		mapped.natEnabled,
		mapped.subnet,
		mapped.ipamMode,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	n.SetVersion(1)
	return nil
}
