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
	vni  uint32
}

func scanNetwork(values []any) (*network, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	name := values[idx.Next()].(string)

	vniValue, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing vni: %w", err)
	}

	return &network{
		base: base{
			id:      id,
			version: int(version),
		},
		name: name,
		vni:  uint32(vniValue),
	}, nil
}

func mapNetwork(n *repositories.Network) *network {
	return &network{
		base: mapBase(n.Base),
		name: n.GetName(),
		vni:  n.GetVni(),
	}
}

func (n *network) Map() *repositories.Network {
	return repositories.NewNetworkFromDB(
		n.name,
		n.vni,
		n.base.MapBase(),
	)
}

type NetworkRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNetworkRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *NetworkRepository {
	return &NetworkRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *NetworkRepository) selectQuery(filter *repositories.NetworkFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"name",
		"vni",
	).From("networks")

	if filter.HasIds() {
		ids := filter.GetIds()
		if len(ids) == 1 {
			s.Where(s.Equal("id", ids[0]))
		} else {
			s.Where(s.In("id", ids))
		}
	}

	if filter.HasVni() {
		s.Where(s.Equal("vni", filter.GetVni()))
	}

	if filter.HasName() {
		s.Where(s.Equal("name", filter.GetName()))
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
		"vni",
	)
	s.Values(
		mapped.id,
		1,
		mapped.name,
		mapped.vni,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	network.SetVersion(1)
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkRepository) CreateDeleteStatement(network *repositories.Network) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("networks")
	s.Where(s.Equal("id", network.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *NetworkRepository) Delete(network *repositories.Network) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, network))
}
