package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/utils/change"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"

	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type node struct {
	base
}

func mapNode(entity *repositories.Node) *node {
	return &node{
		base: mapBase(entity.Base),
	}
}

func (n *node) Map() *repositories.Node {
	return repositories.NewNodeFromDb(
		n.MapBase(),
	)
}

type NodeRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNodeRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *NodeRepository {
	return &NodeRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *NodeRepository) selectQuery(filter *repositories.NodeFilter) *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
	).From("nodes")

	if filter.HasId() {
		s.Where(s.Equal("id", filter.GetId()))
	}

	return s
}

func (r *NodeRepository) First(ctx context.Context, filter *repositories.NodeFilter) (*repositories.Node, error) {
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

	var n node
	results := response.GetQueryResults()
	if len(results) == 0 {
		return nil, repositories.ErrNodeNotFound
	}

	result := results[0]
	fmt.Printf("%+v\n", result)
	// TODO: map result

	return n.Map(), nil
}

func (r *NodeRepository) Insert(ctx context.Context, node *repositories.Node) error {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, node))
	return nil
}

func (r *NodeRepository) CreateInsertStatement(node *repositories.Node) *rqlitehttp.SQLStatement {
	mapped := mapNode(node)

	s := sqlbuilder.InsertInto("nodes")
	s.Cols("id")
	s.Values(
		mapped.id,
	)

	query, params := s.Build()

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
