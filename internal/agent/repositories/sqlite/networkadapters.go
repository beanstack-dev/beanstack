package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/pointer"
	"beanstack/internal/utils/scan"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
)

type networkAdapter struct {
	sqliteBase

	vmId        *string
	microVmId   *string
	containerId *string

	networkId string

	adapterKey    string
	macAddress    string
	addresses     string
	configVersion uint64
}

func (a *networkAdapter) scan(row scan.Row) error {
	err := row.Scan(
		&a.id,
		&a.version,
		&a.vmId,
		&a.microVmId,
		&a.containerId,
		&a.networkId,
		&a.adapterKey,
		&a.macAddress,
		&a.addresses,
		&a.configVersion,
	)
	if err != nil {
		return fmt.Errorf("scanning row: %w", err)
	}

	return nil
}

func mapNetworkAdapter(a *repositories.NetworkAdapter) *networkAdapter {
	var vmId *string
	if a.GetVmId() != nil {
		vmId = pointer.To(a.GetVmId().String())
	}

	var microVmId *string
	if a.GetMicroVmId() != nil {
		microVmId = pointer.To(a.GetMicroVmId().String())
	}

	var containerId *string
	if a.GetContainerId() != nil {
		containerId = pointer.To(a.GetContainerId().String())
	}

	addresses := a.GetAddresses()
	if addresses == nil {
		addresses = []string{}
	}

	addressesJson, err := json.Marshal(addresses)
	if err != nil {
		logging.Logger.Panicf("failed to marshal network adapter addresses: %s", err)
	}

	return &networkAdapter{
		sqliteBase:    mapBase(a.Base),
		vmId:          vmId,
		microVmId:     microVmId,
		containerId:   containerId,
		networkId:     a.GetNetworkId().String(),
		adapterKey:    a.GetAdapterKey(),
		macAddress:    a.GetMacAddress(),
		addresses:     string(addressesJson),
		configVersion: a.GetConfigVersion(),
	}
}

func (a *networkAdapter) Map() *repositories.NetworkAdapter {
	var vmId *uuid.UUID
	if a.vmId != nil {
		vmId = pointer.To(uuid.MustParse(*a.vmId))
	}

	var microVmId *uuid.UUID
	if a.microVmId != nil {
		microVmId = pointer.To(uuid.MustParse(*a.microVmId))
	}

	var containerId *uuid.UUID
	if a.containerId != nil {
		containerId = pointer.To(uuid.MustParse(*a.containerId))
	}

	var addresses []string
	err := json.Unmarshal([]byte(a.addresses), &addresses)
	if err != nil {
		logging.Logger.Panicf("failed to unmarshal network adapter addresses: %s", err)
	}

	return repositories.NewNetworkAdapterFromDB(
		vmId,
		microVmId,
		containerId,
		uuid.MustParse(a.networkId),
		a.adapterKey,
		a.macAddress,
		addresses,
		a.configVersion,
		a.MapBase(),
	)
}

type NetworkAdapterRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteNetworkAdapterRepository(dbFacade DbFacade, changeTracker *change.Tracker, itemType int) *NetworkAdapterRepository {
	return &NetworkAdapterRepository{
		dbFacade:      dbFacade,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *NetworkAdapterRepository) selectQuery(filter *repositories.NetworkAdapterFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"vm_id",
		"microvm_id",
		"container_id",
		"network_id",
		"adapter_key",
		"mac_address",
		"addresses",
		"config_version",
	).From("network_adapters")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	if filter.HasVmId() {
		s.Where(s.Equal("vm_id", filter.GetVmId()))
	}

	if filter.HasMicroVmId() {
		s.Where(s.Equal("microvm_id", filter.GetMicroVmId()))
	}

	if filter.HasContainerId() {
		s.Where(s.Equal("container_id", filter.GetContainerId()))
	}

	if filter.HasNetworkId() {
		s.Where(s.Equal("network_id", filter.GetNetworkId()))
	}

	if filter.HasAdapterKey() {
		s.Where(s.Equal("adapter_key", filter.GetAdapterKey()))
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

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	row := r.dbFacade.QueryRowContext(ctx, query, params...)

	a := &networkAdapter{}
	err := a.scan(row)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrNetworkAdapterNotFound

	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return a.Map(), nil
}

func (r *NetworkAdapterRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.NetworkAdapter, error) {
	return r.First(ctx, repositories.NewNetworkAdapterFilter().WithId(id))
}

func (r *NetworkAdapterRepository) List(ctx context.Context, filter *repositories.NetworkAdapterFilter) ([]*repositories.NetworkAdapter, error) {
	s := r.selectQuery(filter)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	rows, err := r.dbFacade.QueryContext(ctx, query, params...)
	if err != nil {
		return nil, fmt.Errorf("querying sqlite: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer rows.Close()

	adapters := make([]*repositories.NetworkAdapter, 0)
	for rows.Next() {
		a := &networkAdapter{}
		err := a.scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning row: %w", err)
		}
		adapters = append(adapters, a.Map())
	}

	return adapters, nil
}

func (r *NetworkAdapterRepository) Insert(a *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, a))
}

func (r *NetworkAdapterRepository) Update(a *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, a))
}

func (r *NetworkAdapterRepository) ExecuteUpdate(tx *sql.Tx, a *repositories.NetworkAdapter) error {
	if !a.HasChanges() {
		return nil
	}

	newVersion := a.GetVersion().(int) + 1
	mapped := mapNetworkAdapter(a)

	s := sqlbuilder.Update("network_adapters")
	s.Where(s.Equal("id", mapped.id))

	for _, field := range a.GetChanges() {
		switch field {
		case repositories.NetworkAdapterAddressesChange:
			s.SetMore(s.Assign("addresses", mapped.addresses))

		case repositories.NetworkAdapterConfigVersionChange:
			s.SetMore(s.Assign("config_version", mapped.configVersion))

		default:
			return fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", newVersion))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	result, err := tx.ExecContext(context.Background(), query, params...)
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

	a.SetVersion(newVersion)
	a.ClearChanges()
	return nil
}

func (r *NetworkAdapterRepository) Delete(a *repositories.NetworkAdapter) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, a))
}

func (r *NetworkAdapterRepository) ExecuteDelete(tx *sql.Tx, a *repositories.NetworkAdapter) error {
	s := sqlbuilder.DeleteFrom("network_adapters")
	s.Where(s.Equal("id", a.GetId().String()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	return nil
}

func (r *NetworkAdapterRepository) ExecuteInsert(tx *sql.Tx, a *repositories.NetworkAdapter) error {
	mapped := mapNetworkAdapter(a)

	s := sqlbuilder.InsertInto("network_adapters")
	s.Cols(
		"id",
		"version",
		"vm_id",
		"microvm_id",
		"container_id",
		"network_id",
		"adapter_key",
		"mac_address",
		"addresses",
		"config_version",
	)
	s.Values(
		mapped.id,
		1,
		mapped.vmId,
		mapped.microVmId,
		mapped.containerId,
		mapped.networkId,
		mapped.adapterKey,
		mapped.macAddress,
		mapped.addresses,
		mapped.configVersion,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing query: %w", err)
	}

	a.SetVersion(1)
	a.ClearChanges()
	return nil
}
