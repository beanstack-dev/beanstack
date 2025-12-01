package rqlite

import (
	"beanstack/internal/controlplane/db"
	"beanstack/internal/controlplane/repositories"
	"beanstack/internal/controlplane/repositories/rqlite"
	"beanstack/internal/utils/change"
	"context"
	"fmt"

	rqlitehttp "github.com/rqlite/rqlite-go-http"
)

const (
	nodesType = iota
)

type transaction struct {
	client        *rqlitehttp.Client
	changeTracker *change.Tracker

	nodes repositories.NodeRepository
}

func newTransaction(client *rqlitehttp.Client) db.Transaction {
	return &transaction{
		client:        client,
		changeTracker: change.NewTracker(),
	}
}

func (t *transaction) Nodes() repositories.NodeRepository {
	if t.nodes == nil {
		t.nodes = rqlite.NewRqliteNodeRepository(t.changeTracker, nodesType)
	}

	return t.nodes
}

func (t *transaction) Commit(ctx context.Context) error {
	var statements []*rqlitehttp.SQLStatement

	changes := t.changeTracker.GetChanges()
	for _, c := range changes {
		statement, err := createStatement(c)
		if err != nil {
			return fmt.Errorf("failed to create statement: %w", err)
		}

		statements = append(statements, statement)
	}

	_, err := t.client.Execute(ctx, statements, &rqlitehttp.ExecuteOptions{
		Transaction: true,
	})
	if err != nil {
		return fmt.Errorf("failed to apply changes: %w", err)
	}

	return nil
}

func createStatement(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetItemType() {
	case nodesType:
		return getNodeChange(c)

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetItemType())
	}
}

func getNodeChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		panic("not implemented")

	case change.Updated:
		panic("not implemented")

	case change.Deleted:
		panic("not implemented")

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *transaction) Rollback() error {
	return nil
}
