package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/utils/change"
	"context"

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
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteNodeRepository(tracker *change.Tracker, itemType int) *NodeRepository {
	return &NodeRepository{
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *NodeRepository) selectQuery() *sqlbuilder.SelectBuilder {
	return sqlbuilder.Select("*").From("nodes")
}

func (r *NodeRepository) First(ctx context.Context, filter *repositories.NodeFilter) (*repositories.Node, error) {
	//TODO implement me
	panic("implement me")
}

func (r *NodeRepository) Insert(ctx context.Context, node *repositories.Node) error {
	r.changeTracker.Add(change.NewEntry(change.Added, r.itemType, node.GetId(), node))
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
