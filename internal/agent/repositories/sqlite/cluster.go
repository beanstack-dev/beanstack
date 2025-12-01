package sqlite

import (
	"beanstack/internal/agent/repositories"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/logging"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
)

type cluster struct {
	sqliteBase
	address string
}

func mapCluster(entity *repositories.Cluster) *cluster {
	return &cluster{
		sqliteBase: mapBase(entity.Base),
		address:    entity.GetAddress(),
	}
}

func (c *cluster) Map() *repositories.Cluster {
	return repositories.NewClusterFromDB(
		c.address,
		c.sqliteBase.MapBase(),
	)
}

type ClusterRepository struct {
	db            *sql.DB
	changeTracker *change.Tracker
	itemType      int
}

func NewSqliteClusterRepository(db *sql.DB, changeTracker *change.Tracker, itemType int) *ClusterRepository {
	return &ClusterRepository{
		db:            db,
		changeTracker: changeTracker,
		itemType:      itemType,
	}
}

func (r *ClusterRepository) selectQuery(filter *repositories.ClusterFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
		"address",
	).From("clusters")

	return s
}

func (r *ClusterRepository) Any(ctx context.Context, filter *repositories.ClusterFilter) (bool, error) {
	_, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrClusterNotFound) {
		return false, nil
	}

	return true, err
}

func (r *ClusterRepository) FirstOrNil(ctx context.Context, filter *repositories.ClusterFilter) (*repositories.Cluster, error) {
	result, err := r.First(ctx, filter)
	if errors.Is(err, repositories.ErrClusterNotFound) {
		return nil, nil
	}

	return result, err
}

func (r *ClusterRepository) First(ctx context.Context, filter *repositories.ClusterFilter) (*repositories.Cluster, error) {
	s := r.selectQuery(filter)
	s.Limit(1)

	query, args := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)
	row := r.db.QueryRowContext(ctx, query, args...)

	var c cluster
	err := row.Scan(&c.id, &c.address)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, repositories.ErrClusterNotFound
	case err != nil:
		return nil, fmt.Errorf("scanning row: %w", err)
	}

	return c.Map(), nil
}

func (r *ClusterRepository) Insert(_ context.Context, c *repositories.Cluster) error {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, c))
	return nil
}

func (r *ClusterRepository) ExecuteInsert(tx *sql.Tx, c *repositories.Cluster) error {
	mapped := mapCluster(c)

	s := sqlbuilder.InsertInto("clusters")
	s.Cols(
		"id",
		"address",
	)
	s.Values(
		mapped.id,
		mapped.address,
	)

	query, params := s.Build()
	logging.Logger.Debugf("executing query: %s", query)

	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing insert: %w", err)
	}

	c.ClearChanges()
	return nil
}

func (r *ClusterRepository) Update(_ context.Context, c *repositories.Cluster) error {
	r.changeTracker.Add(change.NewEntry(change.Updated, r.itemType, c))
	return nil
}

func (r *ClusterRepository) ExecuteUpdate(tx *sql.Tx, c *repositories.Cluster) error {
	if !c.HasChanges() {
		return nil
	}

	s := sqlbuilder.Update("clusters")
	s.Where(s.Equal("id", c.GetId()))

	for _, field := range c.GetChanges() {
		switch field {
		case repositories.ClusterAddressChange:
			s.SetMore(s.Assign("address", c.GetAddress()))

		default:
			return fmt.Errorf("unsupported change: %s", field)
		}
	}

	query, params := s.Build()
	logging.Logger.Debugf("executing query: %s", query)
	_, err := tx.ExecContext(context.Background(), query, params...)
	if err != nil {
		return fmt.Errorf("executing update: %w", err)
	}

	c.ClearChanges()
	return nil
}
