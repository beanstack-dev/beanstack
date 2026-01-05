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
	networkId  string
	instanceId string
	macAddress string
	networkVni uint32
}

func scanNetworkAdapter(values []any) (*networkAdapter, error) {
	idx := utils.NewCounter()

	id := values[idx.GetAndIncrement()].(string)

	version, err := values[idx.GetAndIncrement()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	networkId := values[idx.GetAndIncrement()].(string)
	instanceId := values[idx.GetAndIncrement()].(string)
	macAddress := values[idx.GetAndIncrement()].(string)

	networkVni, err := values[idx.GetAndIncrement()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing network vni: %w", err)
	}

	return &networkAdapter{
		base: base{
			id:      id,
			version: int(version),
		},
		networkId:  networkId,
		instanceId: instanceId,
		macAddress: macAddress,
		networkVni: uint32(networkVni),
	}, nil
}

func mapNetworkAdapter(a *repositories.NetworkAdapter) *networkAdapter {
	return &networkAdapter{
		base:       mapBase(a.Base),
		networkId:  a.GetNetworkId().String(),
		instanceId: a.GetInstanceId().String(),
		macAddress: a.GetMacAddress(),
		networkVni: a.GetNetworkVni(),
	}
}

func (a *networkAdapter) Map() *repositories.NetworkAdapter {
	return repositories.NewNetworkAdapterFromDB(
		a.base.MapBase(),
		uuid.MustParse(a.instanceId),
		uuid.MustParse(a.networkId),
		a.macAddress,
		a.networkVni,
	)
}

type NetworkAdapterRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNetworkAdapterRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *NetworkAdapterRepository {
	return &NetworkAdapterRepository{
		client:        client,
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
		"network_vni",
	)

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
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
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
	logging.Logger.Debugf("executing query: %s", query)
	response, err := r.client.QuerySingle(ctx, query, args...)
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
		"network_vni",
	)
	s.Values(
		mapped.id,
		mapped.version,
		mapped.instanceId,
		mapped.networkId,
		mapped.macAddress,
		mapped.networkVni,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	networkAdapter.SetVersion(1)
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkAdapterRepository) Delete(networkAdapter *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, networkAdapter))
}

func (r *NetworkAdapterRepository) CreateDeleteStatement(networkAdapter *repositories.NetworkAdapter) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("network_adapters")
	s.Where(s.Equal("id", networkAdapter.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
