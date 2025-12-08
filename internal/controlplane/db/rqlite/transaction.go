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
	instancesType
)

type transaction struct {
	client        *rqlitehttp.Client
	commitErr     error
	changeTracker *change.Tracker

	nodes     *rqlite.NodeRepository
	instances *rqlite.InstanceRepository
	volumes   *rqlite.VolumeRepository
}

func newTransaction(client *rqlitehttp.Client) db.Transaction {
	return &transaction{
		client:        client,
		changeTracker: change.NewTracker(),
	}
}

func (t *transaction) Nodes() repositories.NodeRepository {
	if t.nodes == nil {
		t.nodes = rqlite.NewRqliteNodeRepository(t.client, t.changeTracker, nodesType)
	}

	return t.nodes
}

func (t *transaction) Instances() repositories.InstanceRepository {
	if t.instances == nil {
		t.instances = rqlite.NewRqliteInstanceRepository(t.client, t.changeTracker, instancesType)
	}

	return t.instances
}

func (t *transaction) Volumes() repositories.VolumeRepository {
	if t.volumes == nil {
		t.volumes = rqlite.NewRqliteVolumeRepository(t.client, t.changeTracker, instancesType)
	}

	return t.volumes
}

func (t *transaction) Commit(ctx context.Context) error {
	err := t.commit(ctx)
	t.commitErr = err
	return err
}

func (t *transaction) commit(ctx context.Context) error {
	var statements []*rqlitehttp.SQLStatement

	changes := t.changeTracker.GetChanges()
	for _, c := range changes {
		statement, err := t.createStatement(c)
		if err != nil {
			return fmt.Errorf("failed to create statement: %w", err)
		}

		if statement == nil {
			continue
		}

		statements = append(statements, statement)
	}

	response, err := t.client.Execute(ctx, statements, &rqlitehttp.ExecuteOptions{
		Transaction: true,
	})
	if err != nil {
		return fmt.Errorf("executing sql: %w", err)
	}

	hasError, errorIndex, message := response.HasError()
	if hasError {
		return fmt.Errorf("applying changes: %s. '%s'", message, statements[errorIndex].SQL)
	}

	return nil
}

func (t *transaction) createStatement(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetItemType() {
	case nodesType:
		return t.getNodeChange(c)

	case instancesType:
		return t.getInstanceChange(c)

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetItemType())
	}
}

func (t *transaction) getNodeChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.nodes.CreateInsertStatement(c.GetItem().(*repositories.Node)), nil

	case change.Updated:
		return t.nodes.CreateUpdateStatement(c.GetItem().(*repositories.Node))

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *transaction) getInstanceChange(c *change.Entry) (*rqlitehttp.SQLStatement, error) {
	switch c.GetChangeType() {
	case change.Added:
		return t.instances.CreateInsertStatement(c.GetItem().(*repositories.Instance)), nil

	case change.Updated:
		return t.instances.CreateUpdateStatement(c.GetItem().(*repositories.Instance))

	case change.Deleted:
		return t.instances.CreateDeleteStatement(c.GetItem().(*repositories.Instance))

	default:
		return nil, fmt.Errorf("unknown change type: %d", c.GetChangeType())
	}
}

func (t *transaction) Rollback() error {
	return t.commitErr
}
