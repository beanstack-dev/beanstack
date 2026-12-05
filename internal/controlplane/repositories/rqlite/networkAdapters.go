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

type networkAdapter struct {
	base
	networkId     string
	instanceId    string
	macAddress    string
	aliases       string
	configVersion int
}

func scanNetworkAdapter(values []any) (*networkAdapter, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	instanceId := values[idx.Next()].(string)
	networkId := values[idx.Next()].(string)
	macAddress := values[idx.Next()].(string)
	aliases := values[idx.Next()].(string)

	configVersion, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing config version: %w", err)
	}

	return &networkAdapter{
		base: base{
			id:      id,
			version: int(version),
		},
		networkId:     networkId,
		instanceId:    instanceId,
		macAddress:    macAddress,
		aliases:       aliases,
		configVersion: int(configVersion),
	}, nil
}

func mapNetworkAdapter(a *repositories.NetworkAdapter) *networkAdapter {
	aliases := a.GetAliases()
	if aliases == nil {
		aliases = []string{}
	}

	aliasesJson, err := json.Marshal(aliases)
	if err != nil {
		logging.Logger.Panicf("failed to marshal network adapter aliases: %s", err)
	}

	return &networkAdapter{
		base:          mapBase(a.Base),
		networkId:     a.GetNetworkId().String(),
		instanceId:    a.GetInstanceId().String(),
		macAddress:    a.GetMacAddress(),
		aliases:       string(aliasesJson),
		configVersion: a.GetConfigVersion(),
	}
}

func (a *networkAdapter) Map() *repositories.NetworkAdapter {
	var aliases []string

	err := json.Unmarshal([]byte(a.aliases), &aliases)
	if err != nil {
		logging.Logger.Panicf("failed to unmarshal network adapter aliases: %s", err)
	}

	return repositories.NewNetworkAdapterFromDB(
		a.base.MapBase(),
		uuid.MustParse(a.instanceId),
		uuid.MustParse(a.networkId),
		a.macAddress,
		aliases,
		a.configVersion,
	)
}

type NetworkAdapterRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNetworkAdapterRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *NetworkAdapterRepository {
	return &NetworkAdapterRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *NetworkAdapterRepository) selectQuery(filter *repositories.NetworkAdapterFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"instance_id",
		"network_id",
		"mac_address",
		"aliases",
		"config_version",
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

	if filter.HasNetworkIds() {
		ids := filter.GetNetworkIds()
		if len(ids) == 0 {
			s.Where("1 = 0")
		} else {
			values := make([]any, 0, len(ids))
			for _, id := range ids {
				values = append(values, id)
			}

			s.Where(s.In("network_id", values...))
		}
	}

	return s
}

func (r *NetworkAdapterRepository) Any(ctx context.Context, filter *repositories.NetworkAdapterFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNetworkAdapterNotFound) {
		return false, nil
	}

	return true, err
}

func (r *NetworkAdapterRepository) FirstOrNil(ctx context.Context, filter *repositories.NetworkAdapterFilter) (*repositories.NetworkAdapter, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrNetworkAdapterNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *NetworkAdapterRepository) First(ctx context.Context, filter *repositories.NetworkAdapterFilter) (*repositories.NetworkAdapter, error) {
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
		return nil, repositories.ErrNetworkAdapterNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrNetworkAdapterNotFound
	}

	n, err := scanNetworkAdapter(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning network adapter: %w", err)
	}

	return n.Map(), nil
}

func (r *NetworkAdapterRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.NetworkAdapter, error) {
	return r.First(ctx, repositories.NewNetworkAdapterFilter().WithId(id))
}

func (r *NetworkAdapterRepository) List(ctx context.Context, filter *repositories.NetworkAdapterFilter) ([]*repositories.NetworkAdapter, error) {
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
		return nil, nil
	}

	result := results[0]

	var adapters []*repositories.NetworkAdapter

	for _, values := range result.Values {
		n, err := scanNetworkAdapter(values)
		if err != nil {
			return nil, fmt.Errorf("scanning network adapter: %w", err)
		}

		adapters = append(adapters, n.Map())
	}

	return adapters, nil
}

func (r *NetworkAdapterRepository) Insert(networkAdapter *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, networkAdapter))
}

func (r *NetworkAdapterRepository) CreateInsertStatement(networkAdapter *repositories.NetworkAdapter) *rqlitehttp.SQLStatement {
	mapped := mapNetworkAdapter(networkAdapter)

	s := sqlbuilder.InsertInto("network_adapters")
	s.Cols(
		"id",
		"version",
		"instance_id",
		"network_id",
		"mac_address",
		"aliases",
		"config_version",
	)
	s.Values(
		mapped.id,
		mapped.version,
		mapped.instanceId,
		mapped.networkId,
		mapped.macAddress,
		mapped.aliases,
		mapped.configVersion,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	networkAdapter.SetVersion(1)
	networkAdapter.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkAdapterRepository) Update(networkAdapter *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, networkAdapter))
}

func (r *NetworkAdapterRepository) CreateUpdateStatement(networkAdapter *repositories.NetworkAdapter) (*rqlitehttp.SQLStatement, error) {
	if !networkAdapter.HasChanges() {
		return nil, nil
	}

	mapped := mapNetworkAdapter(networkAdapter)

	s := sqlbuilder.Update("network_adapters")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range networkAdapter.GetChanges() {
		switch field {
		case repositories.NetworkAdapterConfigVersionChange:
			s.SetMore(s.Assign("config_version", mapped.configVersion))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", networkAdapter.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	networkAdapter.SetVersion(networkAdapter.NextVersion())
	networkAdapter.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *NetworkAdapterRepository) Delete(networkAdapter *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, networkAdapter))
}

func (r *NetworkAdapterRepository) CreateDeleteStatement(networkAdapter *repositories.NetworkAdapter) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("network_adapters")
	s.Where(s.Equal("id", networkAdapter.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
