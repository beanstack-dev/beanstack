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

	networkID *string
	address   string

	statusError *string

	networkAdapterID        *string
	desiredNetworkAdapterID *string
}

func scanIPAddress(values []any) (*ipAddress, error) {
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

	var networkID *string
	if raw := values[idx.Next()]; raw != nil {
		networkID = pointer.To(raw.(string))
	}

	adapterValue := values[idx.Next()]

	var networkAdapterID *string
	if adapterValue != nil {
		networkAdapterID = pointer.To(adapterValue.(string))
	}

	desiredAdapterValue := values[idx.Next()]

	var desiredNetworkAdapterID *string
	if desiredAdapterValue != nil {
		desiredNetworkAdapterID = pointer.To(desiredAdapterValue.(string))
	}

	address := values[idx.Next()].(string)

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
		networkID:               networkID,
		networkAdapterID:        networkAdapterID,
		desiredNetworkAdapterID: desiredNetworkAdapterID,
		address:                 address,
		statusError:             statusError,
	}, nil
}

func mapIPAddress(a *repositories.IPAddress) *ipAddress {
	var networkAdapterID *string
	if a.GetNetworkAdapterID() != nil {
		networkAdapterID = pointer.To(a.GetNetworkAdapterID().String())
	}

	var desiredNetworkAdapterID *string
	if a.GetDesiredNetworkAdapterID() != nil {
		desiredNetworkAdapterID = pointer.To(a.GetDesiredNetworkAdapterID().String())
	}

	var networkID *string
	if a.GetNetworkID() != nil {
		networkID = pointer.To(a.GetNetworkID().String())
	}

	return &ipAddress{
		base:                    mapBase(a.Base),
		kind:                    string(a.GetKind()),
		name:                    a.GetName(),
		networkID:               networkID,
		networkAdapterID:        networkAdapterID,
		desiredNetworkAdapterID: desiredNetworkAdapterID,
		address:                 a.GetAddress(),
		statusError:             a.GetStatusError(),
	}
}

func (a *ipAddress) Map() *repositories.IPAddress {
	var networkAdapterID *uuid.UUID
	if a.networkAdapterID != nil {
		networkAdapterID = pointer.To(uuid.MustParse(*a.networkAdapterID))
	}

	var desiredNetworkAdapterID *uuid.UUID
	if a.desiredNetworkAdapterID != nil {
		desiredNetworkAdapterID = pointer.To(uuid.MustParse(*a.desiredNetworkAdapterID))
	}

	var networkID *uuid.UUID
	if a.networkID != nil {
		networkID = pointer.To(uuid.MustParse(*a.networkID))
	}

	return repositories.NewIPAddressFromDB(
		repositories.IPAddressKind(a.kind),
		a.name,
		networkID,
		a.address,
		a.statusError,
		networkAdapterID,
		desiredNetworkAdapterID,
		a.MapBase(),
	)
}

type IPAddressRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteIPAddressRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *IPAddressRepository {
	return &IPAddressRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *IPAddressRepository) selectQuery(filter *repositories.IPAddressFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"kind",
		"name",
		"network_id",
		"network_adapter_id",
		"desired_network_adapter_id",
		"address",
		"status_error",
	).From("ip_addresses")

	if filter.HasID() {
		s.Where(s.Equal("id", filter.GetID()))
	}

	if filter.HasNetworkID() {
		s.Where(s.Equal("network_id", filter.GetNetworkID()))
	}

	if filter.HasNetworkAdapterID() {
		s.Where(s.Equal("network_adapter_id", filter.GetNetworkAdapterID()))
	}

	if filter.HasDesiredNetworkAdapterID() {
		s.Where(s.Equal("desired_network_adapter_id", filter.GetDesiredNetworkAdapterID()))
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

	if filter.IsDiverged() {
		s.Where("desired_network_adapter_id is not network_adapter_id")
	}

	return s
}

func (r *IPAddressRepository) Any(ctx context.Context, filter *repositories.IPAddressFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrIPAddressNotFound) {
		return false, nil
	}

	return true, err
}

func (r *IPAddressRepository) FirstOrNil(ctx context.Context, filter *repositories.IPAddressFilter) (*repositories.IPAddress, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrIPAddressNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *IPAddressRepository) First(ctx context.Context, filter *repositories.IPAddressFilter) (*repositories.IPAddress, error) {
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
		return nil, repositories.ErrIPAddressNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrIPAddressNotFound
	}

	a, err := scanIPAddress(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning ip address: %w", err)
	}

	return a.Map(), nil
}

func (r *IPAddressRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.IPAddress, error) {
	return r.First(ctx, repositories.NewIPAddressFilter().WithID(id))
}

func (r *IPAddressRepository) List(ctx context.Context, filter *repositories.IPAddressFilter) ([]*repositories.IPAddress, error) {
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

	addresses := make([]*repositories.IPAddress, 0, len(result.Values))
	for _, row := range result.Values {
		a, err := scanIPAddress(row)
		if err != nil {
			return nil, fmt.Errorf("scanning ip address: %w", err)
		}

		addresses = append(addresses, a.Map())
	}

	return addresses, nil
}

func (r *IPAddressRepository) Insert(address *repositories.IPAddress) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, address))
}

func (r *IPAddressRepository) CreateInsertStatement(address *repositories.IPAddress) *rqlitehttp.SQLStatement {
	mapped := mapIPAddress(address)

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
		"status_error",
	)
	s.Values(
		mapped.id,
		1,
		mapped.kind,
		mapped.name,
		mapped.networkID,
		mapped.networkAdapterID,
		mapped.desiredNetworkAdapterID,
		mapped.address,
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

func (r *IPAddressRepository) Update(address *repositories.IPAddress) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, address))
}

func (r *IPAddressRepository) CreateUpdateStatement(address *repositories.IPAddress) (*rqlitehttp.SQLStatement, error) {
	if !address.HasChanges() {
		return nil, nil
	}

	mapped := mapIPAddress(address)

	s := sqlbuilder.Update("ip_addresses")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range address.GetChanges() {
		switch field {
		case repositories.IPAddressNetworkAdapterIDChange:
			s.SetMore(s.Assign("network_adapter_id", mapped.networkAdapterID))

		case repositories.IPAddressDesiredNetworkAdapterIDChange:
			s.SetMore(s.Assign("desired_network_adapter_id", mapped.desiredNetworkAdapterID))

		case repositories.IPAddressStatusErrorChange:
			s.SetMore(s.Assign("status_error", mapped.statusError))

		case repositories.IPAddressKindChange:
			s.SetMore(s.Assign("kind", mapped.kind))

		case repositories.IPAddressNameChange:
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

func (r *IPAddressRepository) Delete(address *repositories.IPAddress) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, address))
}

func (r *IPAddressRepository) CreateDeleteStatement(address *repositories.IPAddress) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("ip_addresses")
	s.Where(s.Equal("id", address.GetID()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
