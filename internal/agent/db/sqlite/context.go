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
	dbFacade      sqlite.DbFacade
	changeTracker *change.Tracker

	vms                *sqlite.VmRepository
	networks           *sqlite.NetworkRepository
	networkAdapters    *sqlite.NetworkAdapterRepository
	volumes            *sqlite.VolumeRepository
	containers         *sqlite.ContainerRepository
	microVms           *sqlite.MicroVmRepository
	containerUidRanges *sqlite.ContainerUidRangeRepository
}

func newContext(db *sql.DB) db.Context {
	return &Context{
		db:            db,
		dbFacade:      NewLoggingFacade(db),
		changeTracker: change.NewTracker(),
	}
}

func (c *Context) Vms() repositories.VmRepository {
	if c.vms == nil {
		c.vms = sqlite.NewSqliteVmRepository(c.dbFacade, c.changeTracker, db.VmType)
	}

	return c.vms
}

func (c *Context) Networks() repositories.NetworkRepository {
	if c.networks == nil {
		c.networks = sqlite.NewSqliteNetworkRepository(c.dbFacade, c.changeTracker, db.NetworkType)
	}

	return c.networks
}

func (c *Context) NetworkAdapters() repositories.NetworkAdapterRepository {
	if c.networkAdapters == nil {
		c.networkAdapters = sqlite.NewSqliteNetworkAdapterRepository(c.dbFacade, c.changeTracker, db.NetworkAdapterType)
	}

	return c.networkAdapters
}

func (c *Context) Volumes() repositories.VolumeRepository {
	if c.volumes == nil {
		c.volumes = sqlite.NewSqliteVolumeRepository(c.dbFacade, c.changeTracker, db.VolumeType)
	}

	return c.volumes
}

func (c *Context) Containers() repositories.ContainerRepository {
	if c.containers == nil {
		c.containers = sqlite.NewSqliteContainerRepository(c.dbFacade, c.changeTracker, db.ContainerType)
	}

	return c.containers
}

func (c *Context) MicroVms() repositories.MicroVmRepository {
	if c.microVms == nil {
		c.microVms = sqlite.NewSqliteMicroVmRepository(c.dbFacade, c.changeTracker, db.MicroVmType)
	}

	return c.microVms
}

func (c *Context) ContainerUidRanges() repositories.ContainerUidRangeRepository {
	if c.containerUidRanges == nil {
		c.containerUidRanges = sqlite.NewSqliteContainerUidRangeRepository(c.dbFacade, c.changeTracker, db.ContainerUidRangeType)
	}

	return c.containerUidRanges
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

	case db.ContainerUidRangeType:
		return c.applyContainerUidRangeChange(tx, ch)

	default:
		return fmt.Errorf("unknown change type: %d", ch.GetItemType())
	}
}

func (c *Context) applyVmChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.vms.ExecuteInsert(tx, ch.GetItem().(*repositories.Vm))

	case change.Updated:
		return c.vms.ExecuteUpdate(tx, ch.GetItem().(*repositories.Vm))

	case change.Deleted:
		return c.vms.ExecuteDelete(tx, ch.GetItem().(*repositories.Vm))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyNetworkChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.networks.ExecuteInsert(tx, ch.GetItem().(*repositories.Network))

	case change.Deleted:
		return c.networks.ExecuteDelete(tx, ch.GetItem().(*repositories.Network))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyNetworkAdapterChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.networkAdapters.ExecuteInsert(tx, ch.GetItem().(*repositories.NetworkAdapter))

	case change.Deleted:
		return c.networkAdapters.ExecuteDelete(tx, ch.GetItem().(*repositories.NetworkAdapter))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyVolumeChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.volumes.ExecuteInsert(tx, ch.GetItem().(*repositories.Volume))

	case change.Deleted:
		return c.volumes.ExecuteDelete(tx, ch.GetItem().(*repositories.Volume))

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

	case change.Deleted:
		return c.containers.ExecuteDelete(tx, ch.GetItem().(*repositories.Container))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyContainerUidRangeChange(tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.containerUidRanges.ExecuteInsert(tx, ch.GetItem().(*repositories.ContainerUidRange))

	case change.Updated:
		return c.containerUidRanges.ExecuteUpdate(tx, ch.GetItem().(*repositories.ContainerUidRange))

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

	case change.Deleted:
		return c.microVms.ExecuteDelete(tx, ch.GetItem().(*repositories.MicroVm))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}
