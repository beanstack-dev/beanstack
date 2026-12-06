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

	natEnabled bool
	subnet     string
	ipamMode   string

	dnsMode        string
	dnsNameservers string

	configVersion uint64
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
		&n.dnsMode,
		&n.dnsNameservers,
		&n.configVersion,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapNetwork(n *repositories.Network) *network {
	detailsJSON, err := json.Marshal(n.GetDetails())
	if err != nil {
		logging.Logger.Panicf("failed to marshal network details: %s", err)
	}

	nameservers := n.GetDNSNameservers()
	if nameservers == nil {
		nameservers = []string{}
	}

	nameserversJSON, err := json.Marshal(nameservers)
	if err != nil {
		logging.Logger.Panicf("failed to marshal network dns nameservers: %s", err)
	}

	return &network{
		sqliteBase:     mapBase(n.Base),
		kind:           string(n.GetKind()),
		details:        string(detailsJSON),
		natEnabled:     n.GetNatEnabled(),
		subnet:         n.GetSubnet(),
		ipamMode:       string(n.GetIpamMode()),
		dnsMode:        string(n.GetDNSMode()),
		dnsNameservers: string(nameserversJSON),
		configVersion:  n.GetConfigVersion(),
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

	case repositories.NetworkKindLocal:
		var localDetails repositories.LocalDetails

		err := json.Unmarshal([]byte(n.details), &localDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal local details: %s", err)
		}

		details = &localDetails

	default:
		logging.Logger.Panicf("unknown network kind: %s", n.kind)
	}

	var dnsNameservers []string

	err := json.Unmarshal([]byte(n.dnsNameservers), &dnsNameservers)
	if err != nil {
		logging.Logger.Panicf("failed to unmarshal network dns nameservers: %s", err)
	}

	return repositories.NewNetworkFromDB(
		details,
		n.natEnabled,
		n.subnet,
		repositories.IpamMode(n.ipamMode),
		repositories.DNSMode(n.dnsMode),
		dnsNameservers,
		n.configVersion,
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
		"dns_mode",
		"dns_nameservers",
		"config_version",
	).From("networks")

	if filter.HasID() {
		s.Where(s.Equal("id", filter.GetID()))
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
	return r.First(ctx, repositories.NewNetworkFilter().WithID(id))
}

func (r *NetworkRepository) Insert(n *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, n))
}

func (r *NetworkRepository) Update(n *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, n))
}

func (r *NetworkRepository) ExecuteUpdate(ctx context.Context, tx *sql.Tx, n *repositories.Network) error {
	if !n.HasChanges() {
		return nil
	}

	newVersion := n.GetVersion().(int) + 1
	mapped := mapNetwork(n)

	s := sqlbuilder.Update("networks")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range n.GetChanges() {
		switch field {
		case repositories.NetworkDNSModeChange:
			s.SetMore(s.Assign("dns_mode", mapped.dnsMode))

		case repositories.NetworkDNSNameserversChange:
			s.SetMore(s.Assign("dns_nameservers", mapped.dnsNameservers))

		case repositories.NetworkConfigVersionChange:
			s.SetMore(s.Assign("config_version", mapped.configVersion))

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

	n.SetVersion(newVersion)
	n.ClearChanges()

	return nil
}

func (r *NetworkRepository) Delete(n *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, n))
}

func (r *NetworkRepository) ExecuteDelete(ctx context.Context, tx *sql.Tx, n *repositories.Network) error {
	s := sqlbuilder.DeleteFrom("networks")
	s.Where(s.Equal("id", n.GetID().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(ctx, query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}

func (r *NetworkRepository) ExecuteInsert(ctx context.Context, tx *sql.Tx, n *repositories.Network) error {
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
		"dns_mode",
		"dns_nameservers",
		"config_version",
	)
	s.Values(
		mapped.id,
		1,
		mapped.kind,
		mapped.details,
		mapped.natEnabled,
		mapped.subnet,
		mapped.ipamMode,
		mapped.dnsMode,
		mapped.dnsNameservers,
		mapped.configVersion,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(ctx, query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	n.SetVersion(1)

	return nil
}
