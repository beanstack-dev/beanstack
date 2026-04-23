package rqlite

import (
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"beanstack/internal/utils/change"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/huandu/go-sqlbuilder"
	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

type joinedNode struct {
	id string
}

func scanJoinedNode(values []any) (*joinedNode, error) {
	counter := utils.NewCounter()

	id := values[counter.Next()].(string)

	return &joinedNode{id: id}, nil
}

func mapJoinedNode(j *repositories.JoinedNode) *joinedNode {
	return &joinedNode{
		id: j.GetId().String(),
	}
}

func (j *joinedNode) Map() *repositories.JoinedNode {
	return repositories.NewJoinedNode(
		uuid.MustParse(j.id),
	)
}

type JoinedNodeRepository struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker
	itemType      int
}

func NewRqliteJoinedNodeRepository(client *rqlitehttp.Client, tracker *change.Tracker, itemType int) *JoinedNodeRepository {
	return &JoinedNodeRepository{
		client:        client,
		changeTracker: tracker,
		itemType:      itemType,
	}
}

func (r *JoinedNodeRepository) selectQuery() *sqlbuilder.SelectBuilder {
	s := sqlbuilder.Select(
		"id",
	).From("joined_nodes")
	return s
}

func (r *JoinedNodeRepository) Upsert(joinedNode *repositories.JoinedNode) {
	r.changeTracker.Add(change.NewEntry(-1, r.itemType, joinedNode))
}

func (r *JoinedNodeRepository) Delete(joinedNode *repositories.JoinedNode) {
	r.changeTracker.Add(change.NewEntry(change.Deleted, r.itemType, joinedNode))
}

func (r *JoinedNodeRepository) List(ctx context.Context) ([]*repositories.JoinedNode, error) {
	s := r.selectQuery()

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
	var joinedNodes []*repositories.JoinedNode
	for _, values := range result.Values {
		jn, err := scanJoinedNode(values)
		if err != nil {
			return nil, fmt.Errorf("scanning joined node: %w", err)
		}

		joinedNodes = append(joinedNodes, jn.Map())
	}

	return joinedNodes, nil
}

func (r *JoinedNodeRepository) CreateUpsertStatement(joinedNode *repositories.JoinedNode) *rqlitehttp.SQLStatement {
	mapped := mapJoinedNode(joinedNode)

	s := sqlbuilder.ReplaceInto("joined_nodes").
		Cols("id").
		Values(mapped.id)

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}

func (r *JoinedNodeRepository) CreateDeleteStatement(joinedNode *repositories.JoinedNode) *rqlitehttp.SQLStatement {
	mapped := mapJoinedNode(joinedNode)

	s := sqlbuilder.DeleteFrom("joined_nodes")
	s.Where(s.Equal("id", mapped.id))

	query, params := s.BuildWithFlavor(sqlbuilder.SQLite)
	logging.Logger.Debugf("executing query: %s", query)

	return &rqlitehttp.SQLStatement{
		SQL:              query,
		PositionalParams: params,
	}
}
