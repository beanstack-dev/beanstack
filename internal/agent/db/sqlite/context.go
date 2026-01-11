package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"beanstack/internal/agent/repositories/sqlite"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/change"
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type Context struct {
	db            *sql.DB
	changeTracker *change.Tracker

	cluster         *sqlite.ClusterRepository
	instances       *sqlite.InstanceRepository
	networks        *sqlite.NetworkRepository
	networkAdapters *sqlite.NetworkAdapterRepository
	volumes         *sqlite.VolumeRepository
	containers      *sqlite.ContainerRepository
}

func newContext(db *sql.DB) db.Context {
	return &Context{
		db:            db,
		changeTracker: change.NewTracker(),
	}
}

func (c *Context) Cluster() repositories.ClusterRepository {
	if c.cluster == nil {
		c.cluster = sqlite.NewSqliteClusterRepository(c.db, c.changeTracker, db.ClusterType)
	}

	return c.cluster
}

func (c *Context) Instances() repositories.InstanceRepository {
	if c.instances == nil {
		c.instances = sqlite.NewSqliteInstanceRepository(c.db, c.changeTracker, db.InstanceType)
	}

	return c.instances
}

func (c *Context) Networks() repositories.NetworkRepository {
	if c.networks == nil {
		c.networks = sqlite.NewSqliteNetworkRepository(c.db, c.changeTracker, db.NetworkType)
	}

	return c.networks
}

func (c *Context) NetworkAdapters() repositories.NetworkAdapterRepository {
	if c.networkAdapters == nil {
		c.networkAdapters = sqlite.NewSqliteNetworkAdapterRepository(c.db, c.changeTracker, db.NetworkAdapterType)
	}

	return c.networkAdapters
}

func (c *Context) Volumes() repositories.VolumeRepository {
	if c.volumes == nil {
		c.volumes = sqlite.NewSqliteVolumeRepository(c.db, c.changeTracker, db.VolumeType)
	}

	return c.volumes
}

func (c *Context) Containers() repositories.ContainerRepository {
	if c.containers == nil {
		c.containers = sqlite.NewSqliteContainerRepository(c.db, c.changeTracker, db.ContainerType)
	}

	return c.containers
}

func (c *Context) SaveChanges(_ context.Context) error {
	tx, err := c.db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	defer func() {
		err := tx.Rollback()
		if err != nil && !errors.Is(err, sql.ErrTxDone) {
			logging.Logger.Errorf("failed to rollback transaction: %v", err)
		}
	}()

	changes := c.changeTracker.GetChanges()
	if len(changes) == 0 {
		return nil
	}

	for _, ch := range changes {
		err := c.applyChange(tx, ch)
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

func (c *Context) applyChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetItemType() {
	case db.ClusterType:
		return c.applyClusterChange(tx, ch)

	case db.InstanceType:
		return c.applyInstanceChange(tx, ch)

	case db.NetworkType:
		return c.applyNetworkChange(tx, ch)

	case db.NetworkAdapterType:
		return c.applyNetworkAdapterChange(tx, ch)

	case db.VolumeType:
		return c.applyVolumeChange(tx, ch)

	case db.ContainerType:
		return c.applyContainerChange(tx, ch)

	default:
		return fmt.Errorf("unknown change type: %d", ch.GetItemType())
	}
}

func (c *Context) applyClusterChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.cluster.ExecuteInsert(tx, ch.GetItem().(*repositories.Cluster))

	case change.Updated:
		return c.cluster.ExecuteUpdate(tx, ch.GetItem().(*repositories.Cluster))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyInstanceChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.instances.ExecuteInsert(tx, ch.GetItem().(*repositories.Instance))

	case change.Updated:
		return c.instances.ExecuteUpdate(tx, ch.GetItem().(*repositories.Instance))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyNetworkChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.networks.ExecuteInsert(tx, ch.GetItem().(*repositories.Network))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyNetworkAdapterChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.networkAdapters.ExecuteInsert(tx, ch.GetItem().(*repositories.NetworkAdapter))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyVolumeChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.volumes.ExecuteInsert(tx, ch.GetItem().(*repositories.Volume))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyContainerChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.containers.ExecuteInsert(tx, ch.GetItem().(*repositories.Container))

	case change.Updated:
		return c.containers.ExecuteUpdate(tx, ch.GetItem().(*repositories.Container))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}
