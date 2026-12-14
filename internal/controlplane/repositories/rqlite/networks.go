package rqlite

import (
	"beanstack/internal/controlplane/models"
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

	nodeID *string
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

	var nodeID *string

	if raw := values[idx.Next()]; raw != nil {
		value := raw.(string)
		nodeID = &value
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
		nodeID:         nodeID,
	}, nil
}

func mapNetwork(n *models.Network) *network {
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

	var nodeID *string

	if n.GetNodeID() != nil {
		value := n.GetNodeID().String()
		nodeID = &value
	}

	return &network{
		base:           mapBase(n.Base),
		name:           n.GetName(),
		kind:           string(n.GetKind()),
		details:        string(detailsJSON),
		natEnabled:     n.GetNatEnabled(),
		subnet:         n.GetSubnet(),
		ipamMode:       string(n.GetIpamMode()),
		dnsMode:        string(n.GetDNSMode()),
		dnsNameservers: string(nameserversJSON),
		status:         string(n.GetStatus()),
		statusError:    n.GetStatusError(),
		nodeID:         nodeID,
	}
}

func (n *network) Map() *models.Network {
	var details models.NetworkDetails

	switch models.NetworkKind(n.kind) {
	case models.NetworkKindVlan:
		var vlanDetails models.VlanDetails

		err := json.Unmarshal([]byte(n.details), &vlanDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vlan details: %s", err)
		}

		details = &vlanDetails

	case models.NetworkKindVxlanVtep:
		var vxlanVtepDetails models.VxlanVtepDetails

		err := json.Unmarshal([]byte(n.details), &vxlanVtepDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vxlan vtep details: %s", err)
		}

		details = &vxlanVtepDetails

	case models.NetworkKindVxlanEvpn:
		var vxlanEvpnDetails models.VxlanEvpnDetails

		err := json.Unmarshal([]byte(n.details), &vxlanEvpnDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal vxlan evpn details: %s", err)
		}

		details = &vxlanEvpnDetails

	case models.NetworkKindLocal:
		var localDetails models.LocalDetails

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

	var nodeID *uuid.UUID
	if n.nodeID != nil {
		value := uuid.MustParse(*n.nodeID)
		nodeID = &value
	}

	return models.NewNetworkFromDB(
		n.name,
		details,
		n.natEnabled,
		n.subnet,
		models.IpamMode(n.ipamMode),
		models.DNSMode(n.dnsMode),
		dnsNameservers,
		models.NetworkStatus(n.status),
		n.statusError,
		nodeID,
		n.MapBase(),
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

	if filter.HasIDs() {
		ids := filter.GetIDs()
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
	if errors.Is(err, models.ErrNetworkNotFound) {
		return false, nil
	}

	return true, err
}

func (r *NetworkRepository) FirstOrNil(ctx context.Context, filter *repositories.NetworkFilter) (*models.Network, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, models.ErrNetworkNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *NetworkRepository) First(ctx context.Context, filter *repositories.NetworkFilter) (*models.Network, error) {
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
		return nil, models.ErrNetworkNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, models.ErrNetworkNotFound
	}

	n, err := scanNetwork(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning network: %w", err)
	}

	return n.Map(), nil
}

func (r *NetworkRepository) Find(ctx context.Context, id uuid.UUID) (*models.Network, error) {
	return r.First(ctx, repositories.NewNetworkFilter().WithID(id))
}

func (r *NetworkRepository) List(ctx context.Context, filter *repositories.NetworkFilter) ([]*models.Network, error) {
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
		return nil, models.ErrNetworkNotFound
	}

	result := results[0]

	networks := make([]*models.Network, 0, len(result.Values))
	for _, row := range result.Values {
		n, err := scanNetwork(row)
		if err != nil {
			return nil, fmt.Errorf("scanning network: %w", err)
		}

		networks = append(networks, n.Map())
	}

	return networks, nil
}

func (r *NetworkRepository) Insert(network *models.Network) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, network))
}

func (r *NetworkRepository) CreateInsertStatement(network *models.Network) *rqlitehttp.SQLStatement {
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
		mapped.nodeID,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	network.SetVersion(1)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkRepository) Update(network *models.Network) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, network))
}

func (r *NetworkRepository) CreateUpdateStatement(network *models.Network) (*rqlitehttp.SQLStatement, error) {
	if !network.HasChanges() {
		return nil, nil
	}

	mapped := mapNetwork(network)

	s := sqlbuilder.Update("networks")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range network.GetChanges() {
		switch field {
		case models.NetworkNameChange:
			s.SetMore(s.Assign("name", mapped.name))

		case models.NetworkDNSModeChange:
			s.SetMore(s.Assign("dns_mode", mapped.dnsMode))

		case models.NetworkDNSNameserversChange:
			s.SetMore(s.Assign("dns_nameservers", mapped.dnsNameservers))

		case models.NetworkStatusChange:
			s.SetMore(s.Assign("status", mapped.status))

		case models.NetworkStatusErrorChange:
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

func (r *NetworkRepository) CreateDeleteStatement(network *models.Network) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("networks")
	s.Where(s.Equal("id", network.GetID()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkRepository) Delete(network *models.Network) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, network))
}
