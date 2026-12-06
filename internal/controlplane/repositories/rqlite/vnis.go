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

type vni struct {
	base

	vni uint32

	networkID *string
}

func scanVni(values []any) (*vni, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	vniValue, err := parseUint32(values[idx.Next()])
	if err != nil {
		return nil, fmt.Errorf("parsing vni: %w", err)
	}

	networkValue := values[idx.Next()]

	var networkID *string
	if networkValue != nil {
		networkID = pointer.To(networkValue.(string))
	}

	return &vni{
		base: base{
			id:      id,
			version: int(version),
		},
		vni:       vniValue,
		networkID: networkID,
	}, nil
}

func mapVni(v *repositories.Vni) *vni {
	var networkID *string
	if v.GetNetworkID() != nil {
		networkID = pointer.To(v.GetNetworkID().String())
	}

	return &vni{
		base:      mapBase(v.Base),
		vni:       v.GetVni(),
		networkID: networkID,
	}
}

func (v *vni) Map() *repositories.Vni {
	var networkID *uuid.UUID
	if v.networkID != nil {
		networkID = pointer.To(uuid.MustParse(*v.networkID))
	}

	return repositories.NewVniFromDB(
		v.vni,
		networkID,
		v.MapBase(),
	)
}

type VniRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteVniRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *VniRepository {
	return &VniRepository{
		dbFacade:      dbFacade,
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

	if filter.HasID() {
		s.Where(s.Equal("id", filter.GetID()))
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
	return r.First(ctx, repositories.NewVniFilter().WithID(id))
}

func (r *VniRepository) FindFree(ctx context.Context) (*repositories.Vni, error) {
	s := r.selectQuery(repositories.NewVniFilter())
	s.Where(s.IsNull("network_id"))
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

	response, err := r.dbFacade.QuerySingle(ctx, query, args...)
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

	nextVni, err := parseUint32(rows[0])
	if err != nil {
		return 0, fmt.Errorf("parsing vni: %w", err)
	}

	return nextVni, nil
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
		mapped.networkID,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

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
		case repositories.VniNetworkIDChange:
			s.SetMore(s.Assign("network_id", mapped.networkID))

		default:
			return nil, fmt.Errorf("unsupported change: %v", field)
		}
	}

	s.SetMore(s.Assign("version", vni.NextVersion()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	vni.SetVersion(vni.NextVersion())
	vni.ClearChanges()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}, nil
}
