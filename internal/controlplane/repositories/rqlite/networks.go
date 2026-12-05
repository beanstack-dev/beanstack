package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type network struct {
	base
	name string

	kind    string
	details string

	natEnabled bool
	subnet     string
	ipamMode   string

	dnsMode        string
	dnsNameservers string

	status      string
	statusError *string

	nodeId *string
}

func scanNetwork(values []any) (*network, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	name := values[idx.Next()].(string)

	kind := values[idx.Next()].(string)

	details := values[idx.Next()].(string)

	natEnabled := values[idx.Next()].(bool)
	subnet := values[idx.Next()].(string)
	ipamMode := values[idx.Next()].(string)

	dnsMode := values[idx.Next()].(string)
	dnsNameservers := values[idx.Next()].(string)

	status := values[idx.Next()].(string)

	var statusError *string

	if raw := values[idx.Next()]; raw != nil {
		value := raw.(string)
		statusError = &value
	}

	var nodeId *string

	if raw := values[idx.Next()]; raw != nil {
		value := raw.(string)
		nodeId = &value
	}

	return &network{
		base: base{
			id:      id,
			version: int(version),
		},
		name:           name,
		kind:           kind,
		details:        details,
		natEnabled:     natEnabled,
		subnet:         subnet,
		ipamMode:       ipamMode,
		dnsMode:        dnsMode,
		dnsNameservers: dnsNameservers,
		status:         status,
		statusError:    statusError,
		nodeId:         nodeId,
	}, nil
}

func mapNetwork(n *repositories.Network) *network {
	detailsJson, err := json.Marshal(n.GetDetails())
	if err != nil {
		logging.Logger.Panicf("failed to marshal network details: %s", err)
	}

	nameservers := n.GetDnsNameservers()
	if nameservers == nil {
		nameservers = []string{}
	}

	nameserversJson, err := json.Marshal(nameservers)
	if err != nil {
		logging.Logger.Panicf("failed to marshal network dns nameservers: %s", err)
	}

	var nodeId *string

	if n.GetNodeId() != nil {
		value := n.GetNodeId().String()
		nodeId = &value
	}

	return &network{
		base:           mapBase(n.Base),
		name:           n.GetName(),
		kind:           string(n.GetKind()),
		details:        string(detailsJson),
		natEnabled:     n.GetNatEnabled(),
		subnet:         n.GetSubnet(),
		ipamMode:       string(n.GetIpamMode()),
		dnsMode:        string(n.GetDnsMode()),
		dnsNameservers: string(nameserversJson),
		status:         string(n.GetStatus()),
		statusError:    n.GetStatusError(),
		nodeId:         nodeId,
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

	case repositories.NetworkKindVxlanVtep:
		var vxlanVtepDetails repositories.VxlanVtepDetails

		err := json.Unmarshal([]byte(n.details), &vxlanVtepDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vxlan vtep details: %s", err)
		}

		details = &vxlanVtepDetails

	case repositories.NetworkKindVxlanEvpn:
		var vxlanEvpnDetails repositories.VxlanEvpnDetails

		err := json.Unmarshal([]byte(n.details), &vxlanEvpnDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vxlan evpn details: %s", err)
		}

		details = &vxlanEvpnDetails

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

	var nodeId *uuid.UUID
	if n.nodeId != nil {
		value := uuid.MustParse(*n.nodeId)
		nodeId = &value
	}

	return repositories.NewNetworkFromDB(
		n.name,
		details,
		n.natEnabled,
		n.subnet,
		repositories.IpamMode(n.ipamMode),
		repositories.DnsMode(n.dnsMode),
		dnsNameservers,
		repositories.NetworkStatus(n.status),
		n.statusError,
		nodeId,
		n.base.MapBase(),
	)
}

type NetworkRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNetworkRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *NetworkRepository {
	return &NetworkRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *NetworkRepository) selectQuery(filter *repositories.NetworkFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"name",
		"kind",
		"details",
		"nat_enabled",
		"subnet",
		"ipam_mode",
		"dns_mode",
		"dns_nameservers",
		"status",
		"status_error",
		"node_id",
	).From("networks")

	if filter.HasIds() {
		ids := filter.GetIds()
		if len(ids) == 1 {
			s.Where(s.Equal("id", ids[0]))
		} else {
			values := make([]any, 0, len(ids))
			for _, id := range ids {
				values = append(values, id)
			}

			s.Where(s.In("id", values...))
		}
	}

	if filter.HasName() {
		s.Where(s.Equal("name", filter.GetName()))
	}

	if filter.HasStatuses() {
		statuses := filter.GetStatuses()

		values := make([]any, 0, len(statuses))
		for _, status := range statuses {
			values = append(values, string(status))
		}

		s.Where(s.In("status", values...))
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

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrNetworkNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrNetworkNotFound
	}

	n, err := scanNetwork(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning network: %w", err)
	}

	return n.Map(), nil
}

func (r *NetworkRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Network, error) {
	return r.First(ctx, repositories.NewNetworkFilter().WithId(id))
}

func (r *NetworkRepository) List(ctx context.Context, filter *repositories.NetworkFilter) ([]*repositories.Network, error) {
	s := r.selectQuery(filter)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return nil, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrNetworkNotFound
	}

	result := results[0]

	networks := make([]*repositories.Network, 0, len(result.Values))
	for _, row := range result.Values {
		n, err := scanNetwork(row)
		if err != nil {
			return nil, fmt.Errorf("scanning network: %w", err)
		}

		networks = append(networks, n.Map())
	}

	return networks, nil
}

func (r *NetworkRepository) Insert(network *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, network))
}

func (r *NetworkRepository) CreateInsertStatement(network *repositories.Network) *rqlitehttp.SQLStatement {
	mapped := mapNetwork(network)

	s := sqlbuilder.InsertInto("networks")
	s.Cols(
		"id",
		"version",
		"name",
		"kind",
		"details",
		"nat_enabled",
		"subnet",
		"ipam_mode",
		"dns_mode",
		"dns_nameservers",
		"status",
		"status_error",
		"node_id",
	)
	s.Values(
		mapped.id,
		1,
		mapped.name,
		mapped.kind,
		mapped.details,
		mapped.natEnabled,
		mapped.subnet,
		mapped.ipamMode,
		mapped.dnsMode,
		mapped.dnsNameservers,
		mapped.status,
		mapped.statusError,
		mapped.nodeId,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	network.SetVersion(1)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkRepository) Update(network *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, network))
}

func (r *NetworkRepository) CreateUpdateStatement(network *repositories.Network) (*rqlitehttp.SQLStatement, error) {
	if !network.HasChanges() {
		return nil, nil
	}

	mapped := mapNetwork(network)

	s := sqlbuilder.Update("networks")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range network.GetChanges() {
		switch field {
		case repositories.NetworkNameChange:
			s.SetMore(s.Assign("name", mapped.name))

		case repositories.NetworkDnsModeChange:
			s.SetMore(s.Assign("dns_mode", mapped.dnsMode))

		case repositories.NetworkDnsNameserversChange:
			s.SetMore(s.Assign("dns_nameservers", mapped.dnsNameservers))

		case repositories.NetworkStatusChange:
			s.SetMore(s.Assign("status", mapped.status))

		case repositories.NetworkStatusErrorChange:
			s.SetMore(s.Assign("status_error", mapped.statusError))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", network.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	network.SetVersion(network.NextVersion())
	network.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *NetworkRepository) CreateDeleteStatement(network *repositories.Network) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("networks")
	s.Where(s.Equal("id", network.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkRepository) Delete(network *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, network))
}
