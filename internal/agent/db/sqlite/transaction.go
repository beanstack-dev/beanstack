package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/repositories/sqlite"
	"beanstack/internal/utils/change"
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	clusterType = iota
	instanceType
)

type transaction struct {
	db            *sql.DB
	changeTracker *change.Tracker

	cluster   *sqlite.ClusterRepository
	instances *sqlite.InstanceRepository
}

func newTransaction(db *sql.DB) db.Transaction {
	return &transaction{
		db:            db,
		changeTracker: change.NewTracker(),
	}
}

func (t *transaction) Cluster() repositories.ClusterRepository {
	if t.cluster == nil {
		t.cluster = sqlite.NewSqliteClusterRepository(t.db, t.changeTracker, clusterType)
	}

	return t.cluster
}

func (t *transaction) Instances() repositories.InstanceRepository {
	if t.instances == nil {
		t.instances = sqlite.NewSqliteInstanceRepository(t.db, t.changeTracker, instanceType)
	}

	return t.instances
}

func (t *transaction) Commit(_ context.Context) error {
	tx, err := t.db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	changes := t.changeTracker.GetChanges()
	for _, c := range changes {
		err = t.applyChange(tx, c)
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func (t *transaction) applyChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetItemType() {
	case clusterType:
		return t.applyClusterChange(tx, c)

	case instanceType:
		return t.applyInstanceChange(tx, c)

	default:
		return fmt.Errorf("unknown change type: %d", c.GetItemType())
	}
}

func (t *transaction) applyClusterChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetChangeType() {
	case change.Added:
		return t.cluster.ExecuteInsert(tx, c.GetItem().(*repositories.Cluster))

	case change.Updated:
		return errors.New("not implemented")

	case change.Deleted:
		return errors.New("not implemented")

	default:
		return fmt.Errorf("unsupported change type: %d", c.GetChangeType())
	}
}

func (t *transaction) applyInstanceChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetChangeType() {
	case change.Added:
		return t.instances.ExecuteInsert(tx, c.GetItem().(*repositories.Instance))

	default:
		return fmt.Errorf("unsupported change type: %d", c.GetChangeType())
	}
}

func (t *transaction) Rollback() error {
	return nil
}
