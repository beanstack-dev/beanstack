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

	config          *sqlite.ConfigRepository
	vms             *sqlite.VmRepository
	networks        *sqlite.NetworkRepository
	networkAdapters *sqlite.NetworkAdapterRepository
	volumes         *sqlite.VolumeRepository
	containers      *sqlite.ContainerRepository
	microVms        *sqlite.MicroVmRepository
}

func newContext(db *sql.DB) db.Context {
	return &Context{
		db:            db,
		changeTracker: change.NewTracker(),
	}
}

func (c *Context) Config() repositories.ConfigRepository {
	if c.config == nil {
		c.config = sqlite.NewSqliteConfigRepository(c.db, c.changeTracker, db.ClusterType)
	}

	return c.config
}

func (c *Context) Vms() repositories.VmRepository {
	if c.vms == nil {
		c.vms = sqlite.NewSqliteVmRepository(c.db, c.changeTracker, db.VmType)
	}

	return c.vms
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

func (c *Context) MicroVms() repositories.MicroVmRepository {
	if c.microVms == nil {
		c.microVms = sqlite.NewSqliteMicroVmRepository(c.db, c.changeTracker, db.MicroVmType)
	}

	return c.microVms
}

func (c *Context) SaveChanges(ctx context.Context) error {
	logger := logging.FromContext(ctx)

	tx, err := c.db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	defer func() {
		err := tx.Rollback()
		if err != nil && !errors.Is(err, sql.ErrTxDone) {
			logger.Errorf("failed to rollback transaction: %v", err)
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

	case db.VmType:
		return c.applyVmChange(tx, ch)

	case db.NetworkType:
		return c.applyNetworkChange(tx, ch)

	case db.NetworkAdapterType:
		return c.applyNetworkAdapterChange(tx, ch)

	case db.VolumeType:
		return c.applyVolumeChange(tx, ch)

	case db.ContainerType:
		return c.applyContainerChange(tx, ch)

	case db.MicroVmType:
		return c.applyMicroVmChange(tx, ch)

	default:
		return fmt.Errorf("unknown change type: %d", ch.GetItemType())
	}
}

func (c *Context) applyClusterChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.config.ExecuteInsert(tx, ch.GetItem().(*repositories.Config))

	case change.Updated:
		return c.config.ExecuteUpdate(tx, ch.GetItem().(*repositories.Config))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyVmChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.vms.ExecuteInsert(tx, ch.GetItem().(*repositories.Vm))

	case change.Updated:
		return c.vms.ExecuteUpdate(tx, ch.GetItem().(*repositories.Vm))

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

func (c *Context) applyMicroVmChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.microVms.ExecuteInsert(tx, ch.GetItem().(*repositories.MicroVm))

	case change.Updated:
		return c.microVms.ExecuteUpdate(tx, ch.GetItem().(*repositories.MicroVm))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}
