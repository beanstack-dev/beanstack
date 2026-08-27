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

type pool struct {
	base
	name string

	driver  string
	details string
}

func scanPool(values []any) (*pool, error) {
	idx := utils.NewCounter()

	id := values[idx.Next()].(string)

	version, err := values[idx.Next()].(json.Number).Int64()
	if err != nil {
		return nil, fmt.Errorf("parsing version: %w", err)
	}

	name := values[idx.Next()].(string)

	driver := values[idx.Next()].(string)
	details := values[idx.Next()].(string)

	return &pool{
		base: base{
			id:      id,
			version: int(version),
		},
		name:    name,
		driver:  driver,
		details: details,
	}, nil
}

func mapPool(p *repositories.Pool) *pool {
	detailsJson, err := json.Marshal(p.GetDetails())
	if err != nil {
		logging.Logger.Panicf("failed to marshal pool details: %s", err)
	}

	return &pool{
		base:    mapBase(p.Base),
		name:    p.GetName(),
		driver:  string(p.GetDriver()),
		details: string(detailsJson),
	}
}

func (p *pool) Map() *repositories.Pool {
	var details repositories.PoolDetails
	switch repositories.PoolDriver(p.driver) {
	case repositories.PoolDriverCeph:
		var cephDetails repositories.CephPoolDetails
		err := json.Unmarshal([]byte(p.details), &cephDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal ceph pool details: %s", err)
		}
		details = &cephDetails

	case repositories.PoolDriverLocal:
		var localDetails repositories.LocalPoolDetails
		err := json.Unmarshal([]byte(p.details), &localDetails)
		if err != nil {
			logging.Logger.Panicf("failed to unmarshal local pool details: %s", err)
		}
		details = &localDetails

	default:
		logging.Logger.Panicf("unknown pool driver: %s", p.driver)
	}

	return repositories.NewPoolFromDB(
		p.name,
		details,
		p.base.MapBase(),
	)
}

type PoolRepository struct {
	dbFacade      DbFacade
	changeTracker *change.Tracker
	itemType      int
}

func NewRqlitePoolRepository(dbFacade DbFacade, tracker *change.Tracker, itemType int) *PoolRepository {
	return &PoolRepository{
		dbFacade:      dbFacade,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *PoolRepository) selectQuery(filter *repositories.PoolFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"version",
		"name",
		"driver",
		"details",
	).From("pools")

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

	return s
}

func (r *PoolRepository) Any(ctx context.Context, filter *repositories.PoolFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrPoolNotFound) {
		return false, nil
	}

	return true, err
}

func (r *PoolRepository) FirstOrNil(ctx context.Context, filter *repositories.PoolFilter) (*repositories.Pool, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrPoolNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *PoolRepository) First(ctx context.Context, filter *repositories.PoolFilter) (*repositories.Pool, error) {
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
		return nil, repositories.ErrPoolNotFound
	}

	result := results[0]
	if len(result.Values) == 0 {
		return nil, repositories.ErrPoolNotFound
	}

	p, err := scanPool(result.Values[0])
	if err != nil {
		return nil, fmt.Errorf("scanning pool: %w", err)
	}

	return p.Map(), nil
}

func (r *PoolRepository) Find(ctx context.Context, id uuid.UUID) (*repositories.Pool, error) {
	return r.First(ctx, repositories.NewPoolFilter().WithId(id))
}

func (r *PoolRepository) List(ctx context.Context, filter *repositories.PoolFilter) ([]*repositories.Pool, error) {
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
		return nil, repositories.ErrPoolNotFound
	}

	result := results[0]
	pools := make([]*repositories.Pool, 0, len(result.Values))
	for _, row := range result.Values {
		p, err := scanPool(row)
		if err != nil {
			return nil, fmt.Errorf("scanning pool: %w", err)
		}

		pools = append(pools, p.Map())
	}

	return pools, nil
}

func (r *PoolRepository) Insert(pool *repositories.Pool) {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, pool))
}

func (r *PoolRepository) CreateInsertStatement(pool *repositories.Pool) *rqlitehttp.SQLStatement {
	mapped := mapPool(pool)

	s := sqlbuilder.InsertInto("pools")
	s.Cols(
		"id",
		"version",
		"name",
		"driver",
		"details",
	)
	s.Values(
		mapped.id,
		1,
		mapped.name,
		mapped.driver,
		mapped.details,
	)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	pool.SetVersion(1)
	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *PoolRepository) CreateDeleteStatement(pool *repositories.Pool) *rqlitehttp.SQLStatement {
	s := sqlbuilder.DeleteFrom("pools")
	s.Where(s.Equal("id", pool.GetId()))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *PoolRepository) Delete(pool *repositories.Pool) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, pool))
}
