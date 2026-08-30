package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type ipAddress struct {
	base

	kind string
	name *string

	networkId *string
	address   string

	status      string
	statusError *string

	networkAdapterId        *string
	desiredNetworkAdapterId *string
}

func scanIpAddress(values []any) (*ipAddress, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	kind := values[idx.Next()].(string)

	var name *string
	if raw := values[idx.Next()]; raw != nil {
		name = pointer.To(raw.(string))
	}

	var networkId *string
	if raw := values[idx.Next()]; raw != nil {
		networkId = pointer.To(raw.(string))
	}

	adapterValue := values[idx.Next()]
	var networkAdapterId *string
	if adapterValue != nil {
		networkAdapterId = pointer.To(adapterValue.(string))
	}

	desiredAdapterValue := values[idx.Next()]
	var desiredNetworkAdapterId *string
	if desiredAdapterValue != nil {
		desiredNetworkAdapterId = pointer.To(desiredAdapterValue.(string))
	}

	address := values[idx.Next()].(string)

	status := values[idx.Next()].(string)

	var statusError *string
	if raw := values[idx.Next()]; raw != nil {
		statusError = pointer.To(raw.(string))
	}

	return &ipAddress{
		base: base{
			id:      id,
			version: int(version),
		},
		kind:                    kind,
		name:                    name,
		networkId:               networkId,
		networkAdapterId:        networkAdapterId,
		desiredNetworkAdapterId: desiredNetworkAdapterId,
		address:                 address,
		status:                  status,
		statusError:             statusError,
	}, nil
}

func mapIpAddress(a *repositories.IpAddress) *ipAddress {
	var networkAdapterId *string
	if a.GetNetworkAdapterId() != nil {
		networkAdapterId = pointer.To(a.GetNetworkAdapterId().String())
	}

	var desiredNetworkAdapterId *string
	if a.GetDesiredNetworkAdapterId() != nil {
		desiredNetworkAdapterId = pointer.To(a.GetDesiredNetworkAdapterId().String())
	}

	var networkId *string
	if a.GetNetworkId() != nil {
		networkId = pointer.To(a.GetNetworkId().String())
	}

	return &ipAddress{
		base:                    mapBase(a.Base),
		kind:                    string(a.GetKind()),
		name:                    a.GetName(),
		networkId:               networkId,
		networkAdapterId:        networkAdapterId,
		desiredNetworkAdapterId: desiredNetworkAdapterId,
		address:                 a.GetAddress(),
		status:                  string(a.GetStatus()),
		statusError:             a.GetStatusError(),
	}
}

func (a *ipAddress) Map() *repositories.IpAddress {
	var networkAdapterId *uuid.UUID
	if a.networkAdapterId != nil {
		networkAdapterId = pointer.To(uuid.MustParse(*a.networkAdapterId))
	}

	var desiredNetworkAdapterId *uuid.UUID
	if a.desiredNetworkAdapterId != nil {
		desiredNetworkAdapterId = pointer.To(uuid.MustParse(*a.desiredNetworkAdapterId))
	}

	var networkId *uuid.UUID
	if a.networkId != nil {
		networkId = pointer.To(uuid.MustParse(*a.networkId))
	}

	return repositories.NewIpAddressFromDB(
		repositories.IpAddressKind(a.kind),
		a.name,
		networkId,
		a.address,
		repositories.IpAddressStatus(a.status),
		a.statusError,
		networkAdapterId,
		desiredNetworkAdapterId,
		a.MapBase(),
	)
}

type IpAddressRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteIpAddressRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *IpAddressRepository {
	return &IpAddressRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *IpAddressRepository) selectQuery(filter *repositories.IpAddressFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"kind",
		"name",
		"network_id",
		"network_adapter_id",
		"desired_network_adapter_id",
		"address",
		"status",
		"status_error",
	).From("ip_addresses")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasNetworkId() {
		s.Where(s.Equal("network_id", filter.GetNetworkId()))
	}

	if filter.HasNetworkAdapterId() {
		s.Where(s.Equal("network_adapter_id", filter.GetNetworkAdapterId()))
	}

	if filter.HasDesiredNetworkAdapterId() {
		s.Where(s.Equal("desired_network_adapter_id", filter.GetDesiredNetworkAdapterId()))
	}

	if filter.HasAddress() {
		s.Where(s.Equal("address", filter.GetAddress()))
	}

	if filter.IsFree() {
		s.Where(s.IsNull("network_adapter_id"))
	}

	if filter.HasKind() {
		s.Where(s.Equal("kind", string(filter.GetKind())))
	}

	if filter.HasName() {
		s.Where(s.Equal("name", filter.GetName()))
	}

	return s
}

func (r *IpAddressRepository) Any(ctx context.Context, filter *repositories.IpAddressFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrIpAddressNotFound) {
		return false, nil
	}

	return true, err
}

func (r *IpAddressRepository) FirstOrNil(ctx context.Context, filter *repositories.IpAddressFilter) (*repositories.IpAddress, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrIpAddressNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *IpAddressRepository) First(ctx context.Context, filter *repositories.IpAddressFilter) (*repositories.IpAddress, error) {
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
		return nil, repositories.ErrIpAddressNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrIpAddressNotFound
	}

	a, err := scanIpAddress(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning ip address: %w", err)
	}

	return a.Map(), nil
}

func (r *IpAddressRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.IpAddress, error) {
	return r.First(ctx, repositories.NewIpAddressFilter().WithId(id))
}

func (r *IpAddressRepository) List(ctx context.Context, filter *repositories.IpAddressFilter) ([]*repositories.IpAddress, error) {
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
	addresses := make([]*repositories.IpAddress, 0, len(result.Values))
	for _, row := range result.Values {
		a, err := scanIpAddress(row)
		if err != nil {
			return nil, fmt.Errorf("scanning ip address: %w", err)
		}

		addresses = append(addresses, a.Map())
	}

	return addresses, nil
}

func (r *IpAddressRepository) Insert(address *repositories.IpAddress) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, address))
}

func (r *IpAddressRepository) CreateInsertStatement(address *repositories.IpAddress) *rqlitehttp.SQLStatement {
	mapped := mapIpAddress(address)

	s := sqlbuilder.InsertInto("ip_addresses")
	s.Cols(
		"id",
		"version",
		"kind",
		"name",
		"network_id",
		"network_adapter_id",
		"desired_network_adapter_id",
		"address",
		"status",
		"status_error",
	)
	s.Values(
		mapped.id,
		1,
		mapped.kind,
		mapped.name,
		mapped.networkId,
		mapped.networkAdapterId,
		mapped.desiredNetworkAdapterId,
		mapped.address,
		mapped.status,
		mapped.statusError,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	address.SetVersion(1)
	address.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *IpAddressRepository) Update(address *repositories.IpAddress) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, address))
}

func (r *IpAddressRepository) CreateUpdateStatement(address *repositories.IpAddress) (*rqlitehttp.SQLStatement, error) {
	if !address.HasChanges() {
		return nil, nil
	}

	mapped := mapIpAddress(address)

	s := sqlbuilder.Update("ip_addresses")
	s.Where(s.Equal("id", mapped.id))
	for _, field := range address.GetChanges() {
		switch field {
		case repositories.IpAddressNetworkAdapterIdChange:
			s.SetMore(s.Assign("network_adapter_id", mapped.networkAdapterId))

		case repositories.IpAddressDesiredNetworkAdapterIdChange:
			s.SetMore(s.Assign("desired_network_adapter_id", mapped.desiredNetworkAdapterId))

		case repositories.IpAddressStatusChange:
			s.SetMore(s.Assign("status", mapped.status))

		case repositories.IpAddressStatusErrorChange:
			s.SetMore(s.Assign("status_error", mapped.statusError))

		case repositories.IpAddressKindChange:
			s.SetMore(s.Assign("kind", mapped.kind))

		case repositories.IpAddressNameChange:
			s.SetMore(s.Assign("name", mapped.name))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", address.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	address.SetVersion(address.NextVersion())
	address.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}

func (r *IpAddressRepository) Delete(address *repositories.IpAddress) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, address))
}

func (r *IpAddressRepository) CreateDeleteStatement(address *repositories.IpAddress) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("ip_addresses")
	s.Where(s.Equal("id", address.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
