package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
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

type vni struct {
	base

	vni uint32

	networkId *string
}

func scanVni(values []any) (*vni, error) {
	idx := utils.NewCounter()

	id := values[idx.GetAndIncrement()].(string)

	version, err := values[idx.GetAndIncrement()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	vniValue, err := values[idx.GetAndIncrement()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing vni: %w", err)
	}

	networkValue := values[idx.GetAndIncrement()]
	var networkId *string
	if networkValue != nil {
		networkId = pointer.To(networkValue.(string))
	}

	return &vni{
		base: base{
			id:      id,
			version: int(version),
		},
		vni:       uint32(vniValue),
		networkId: networkId,
	}, nil
}

func mapVni(v *repositories.Vni) *vni {
	var networkId *string
	if v.GetNetworkId() != nil {
		networkId = pointer.To(v.GetNetworkId().String())
	}

	return &vni{
		base:      mapBase(v.Base),
		vni:       v.GetVni(),
		networkId: networkId,
	}
}

func (v *vni) Map() *repositories.Vni {
	var networkId *uuid.UUID
	if v.networkId != nil {
		networkId = pointer.To(uuid.MustParse(*v.networkId))
	}

	return repositories.NewVniFromDB(
		v.vni,
		networkId,
		v.MapBase(),
	)
}

type VniRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteVniRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *VniRepository {
	return &VniRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *VniRepository) selectQuery(filter *repositories.VniFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"vni",
		"network_id",
	).From("vnis")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	return s
}

func (r *VniRepository) Any(ctx context.Context, filter *repositories.VniFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVniNotFound) {
		return false, nil
	}

	return true, err
}

func (r *VniRepository) FirstOrNil(ctx context.Context, filter *repositories.VniFilter) (*repositories.Vni, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrVniNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *VniRepository) First(ctx context.Context, filter *repositories.VniFilter) (*repositories.Vni, error) {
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
		return nil, repositories.ErrVniNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrVniNotFound
	}

	v, err := scanVni(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning vni: %w", err)
	}

	return v.Map(), nil
}

func (r *VniRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Vni, error) {
	return r.First(ctx, repositories.NewVniFilter().WithId(id))
}

func (r *VniRepository) FindFree(ctx context.Context) (*repositories.Vni, error) {
	s := r.selectQuery(repositories.NewVniFilter())
	s.Where(s.IsNull("network_id"))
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
		return nil, nil
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, nil
	}

	v, err := scanVni(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning vni: %w", err)
	}

	return v.Map(), nil
}

func (r *VniRepository) GetNextVni(ctx context.Context) (uint32, error) {
	s := sqlbuilder.Select("coalesce(max(vni) + 1, 1)")
	s.From("vnis")
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	response, err := r.client.QuerySingle(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("querying rqlite: %w", err)
	}

	hasError, _, message := response.HasError()
	if hasError {
		return 0, fmt.Errorf("querying rqlite: %s", message)
	}

	results := response.GetQueryResults()
	if len(results) == 0 {
		return 1, nil
	}

	result := results[0]
	if len(result.Values) == 0 {
		return 1, nil
	}

	rows := result.Values[0]
	if len(rows) == 0 {
		return 1, nil
	}

	nextVni, err := rows[0].(json.Number).Int64()
	if err != nil {
		return 0, fmt.Errorf("parsing vni: %w", err)
	}

	return uint32(nextVni), nil
}

func (r *VniRepository) Insert(vni *repositories.Vni) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, vni))
}

func (r *VniRepository) CreateInsertStatement(vni *repositories.Vni) *rqlitehttp.SQLStatement {
	mapped := mapVni(vni)

	s := sqlbuilder.InsertInto("vnis")
	s.Cols(
		"id",
		"version",
		"vni",
		"network_id",
	)
	s.Values(
		mapped.id,
		1,
		mapped.vni,
		mapped.networkId,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	vni.SetVersion(1)
	vni.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *VniRepository) Update(vni *repositories.Vni) {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, vni))
}

func (r *VniRepository) CreateUpdateStatement(vni *repositories.Vni) (*rqlitehttp.SQLStatement, error) {
	if !vni.HasChanges() {
		return nil, nil
	}

	mapped := mapVni(vni)

	s := sqlbuilder.Update("vnis")
	s.Where(s.Equal("id", mapped.id))
	for _, field := range vni.GetChanges() {
		switch field {
		case repositories.VniNetworkIdChange:
			s.SetMore(s.Assign("network_id", mapped.networkId))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", mapped.version+1))
	s.Where(s.Equal("version", mapped.version))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	vni.SetVersion(mapped.version + 1)
	vni.ClearChanges()
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}
