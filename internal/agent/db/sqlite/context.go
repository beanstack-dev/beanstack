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
	networkType
	networkAdapterType
)

type Context struct {
	db            *sql.DB
	changeTracker *change.Tracker

	cluster         *sqlite.ClusterRepository
	instances       *sqlite.InstanceRepository
	networks        *sqlite.NetworkRepository
	networkAdapters *sqlite.NetworkAdapterRepository
}

func newTransaction(db *sql.DB) db.Context {
	return &Context{
		db:            db,
		changeTracker: change.NewTracker(),
	}
}

func (t *Context) Cluster() repositories.ClusterRepository {
	if t.cluster == nil {
		t.cluster = sqlite.NewSqliteClusterRepository(t.db, t.changeTracker, clusterType)
	}

	return t.cluster
}

func (t *Context) Instances() repositories.InstanceRepository {
	if t.instances == nil {
		t.instances = sqlite.NewSqliteInstanceRepository(t.db, t.changeTracker, instanceType)
	}

	return t.instances
}

func (t *Context) Networks() repositories.NetworkRepository {
	if t.networks == nil {
		t.networks = sqlite.NewSqliteNetworkRepository(t.db, t.changeTracker, networkType)
	}

	return t.networks
}

func (t *Context) NetworkAdapters() repositories.NetworkAdapterRepository {
	if t.networkAdapters == nil {
		t.networkAdapters = sqlite.NewSqliteNetworkAdapterRepository(t.db, t.changeTracker, networkAdapterType)
	}

	return t.networkAdapters
}

func (t *Context) SaveChanges(_ context.Context) error {
	tx, err := t.db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	changes := t.changeTracker.GetChanges()
	for _, c := range changes {
		err := t.applyChange(tx, c)
		if err != nil {
			return fmt.Errorf("executing changes: %w", err)
		}
	}

	err = tx.Commit()
	if err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	// TODO: clear changes?
	return nil
}

func (t *Context) applyChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetItemType() {
	case clusterType:
		return t.applyClusterChange(tx, c)

	case instanceType:
		return t.applyInstanceChange(tx, c)

	case networkType:
		return t.applyNetworkChange(tx, c)

	case networkAdapterType:
		return t.applyNetworkAdapterChange(tx, c)

	default:
		return fmt.Errorf("unknown change type: %d", c.GetItemType())
	}
}

func (t *Context) applyClusterChange(tx *sql.Tx, c *change.Entry) error {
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

func (t *Context) applyInstanceChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetChangeType() {
	case change.Added:
		return t.instances.ExecuteInsert(tx, c.GetItem().(*repositories.Instance))

	case change.Updated:
		return t.instances.ExecuteUpdate(tx, c.GetItem().(*repositories.Instance))

	default:
		return fmt.Errorf("unsupported change type: %d", c.GetChangeType())
	}
}

func (t *Context) applyNetworkChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetChangeType() {
	case change.Added:
		return t.networks.ExecuteInsert(tx, c.GetItem().(*repositories.Network))

	default:
		return fmt.Errorf("unsupported change type: %d", c.GetChangeType())
	}
}

func (t *Context) applyNetworkAdapterChange(tx *sql.Tx, c *change.Entry) error {
	switch c.GetChangeType() {
	case change.Added:
		return t.networkAdapters.ExecuteInsert(tx, c.GetItem().(*repositories.NetworkAdapter))

	default:
		return fmt.Errorf("unsupported change type: %d", c.GetChangeType())
	}
}
