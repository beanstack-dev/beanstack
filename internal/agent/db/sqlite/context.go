package sqlite

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/models"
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

	vms                *sqlite.VMRepository
	networks           *sqlite.NetworkRepository
	networkAdapters    *sqlite.NetworkAdapterRepository
	containers         *sqlite.ContainerRepository
	microVms           *sqlite.MicroVMRepository
	containerUIDRanges *sqlite.ContainerUIDRangeRepository
}

func newContext(db *sql.DB) db.Context {
	return &Context{
		db:            db,
		dbFacade:      NewLoggingFacade(db),
		changeTracker: change.NewTracker(),
	}
}

func (c *Context) Vms() repositories.VMRepository {
	if c.vms == nil {
		c.vms = sqlite.NewSqliteVMRepository(c.dbFacade, c.changeTracker, db.VMType)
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

func (c *Context) Containers() repositories.ContainerRepository {
	if c.containers == nil {
		c.containers = sqlite.NewSqliteContainerRepository(c.dbFacade, c.changeTracker, db.ContainerType)
	}

	return c.containers
}

func (c *Context) MicroVms() repositories.MicroVMRepository {
	if c.microVms == nil {
		c.microVms = sqlite.NewSqliteMicroVMRepository(c.dbFacade, c.changeTracker, db.MicroVMType)
	}

	return c.microVms
}

func (c *Context) ContainerUIDRanges() repositories.ContainerUIDRangeRepository {
	if c.containerUIDRanges == nil {
		c.containerUIDRanges = sqlite.NewSqliteContainerUIDRangeRepository(c.dbFacade, c.changeTracker, db.ContainerUIDRangeType)
	}

	return c.containerUIDRanges
}

func (c *Context) SaveChanges(ctx context.Context) error {
	logger := logging.FromContext(ctx)

	tx, err := c.db.BeginTx(ctx, nil)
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
		err := c.applyChange(ctx, tx, ch)
		if err != nil {
			return saveChangesError(ch.GetItemType(), err)
		}
	}

	err = tx.Commit()
	if err != nil {
		return saveChangesError(noItemType, err)
	}

	// TODO: clear changes?
	return nil
}

const noItemType = -1

func saveChangesError(itemType int, cause error) error {
	if errors.Is(cause, models.ErrConcurrentUpdate) {
		return fmt.Errorf("executing changes: %w", cause)
	}

	table := ""

	if itemType != noItemType {
		var err error

		table, err = tableOf(itemType)
		if err != nil {
			return err
		}
	}

	saveErr := db.SaveChangesError{
		Msg:       cause.Error(),
		Table:     table,
		Violation: db.ParseConstraintViolation(cause.Error()),
		Cause:     cause,
	}

	domainErr := constraintError(saveErr.Violation, saveErr.Table)
	if domainErr != nil {
		return fmt.Errorf("%w: %w", domainErr, saveErr)
	}

	return saveErr
}

func (c *Context) applyChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetItemType() {
	case db.VMType:
		return c.applyVMChange(ctx, tx, ch)

	case db.NetworkType:
		return c.applyNetworkChange(ctx, tx, ch)

	case db.NetworkAdapterType:
		return c.applyNetworkAdapterChange(ctx, tx, ch)

	case db.ContainerType:
		return c.applyContainerChange(ctx, tx, ch)

	case db.MicroVMType:
		return c.applyMicroVMChange(ctx, tx, ch)

	case db.ContainerUIDRangeType:
		return c.applyContainerUIDRangeChange(ctx, tx, ch)

	default:
		return fmt.Errorf("unknown change type: %d", ch.GetItemType())
	}
}

func (c *Context) applyVMChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.vms.ExecuteInsert(ctx, tx, ch.GetItem().(*models.VM))

	case change.Updated:
		return c.vms.ExecuteUpdate(ctx, tx, ch.GetItem().(*models.VM))

	case change.Deleted:
		return c.vms.ExecuteDelete(ctx, tx, ch.GetItem().(*models.VM))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyNetworkChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.networks.ExecuteInsert(ctx, tx, ch.GetItem().(*models.Network))

	case change.Updated:
		return c.networks.ExecuteUpdate(ctx, tx, ch.GetItem().(*models.Network))

	case change.Deleted:
		return c.networks.ExecuteDelete(ctx, tx, ch.GetItem().(*models.Network))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyNetworkAdapterChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.networkAdapters.ExecuteInsert(ctx, tx, ch.GetItem().(*models.NetworkAdapter))

	case change.Updated:
		return c.networkAdapters.ExecuteUpdate(ctx, tx, ch.GetItem().(*models.NetworkAdapter))

	case change.Deleted:
		return c.networkAdapters.ExecuteDelete(ctx, tx, ch.GetItem().(*models.NetworkAdapter))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyContainerChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.containers.ExecuteInsert(ctx, tx, ch.GetItem().(*models.Container))

	case change.Updated:
		return c.containers.ExecuteUpdate(ctx, tx, ch.GetItem().(*models.Container))

	case change.Deleted:
		return c.containers.ExecuteDelete(ctx, tx, ch.GetItem().(*models.Container))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyContainerUIDRangeChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.containerUIDRanges.ExecuteInsert(ctx, tx, ch.GetItem().(*models.ContainerUIDRange))

	case change.Updated:
		return c.containerUIDRanges.ExecuteUpdate(ctx, tx, ch.GetItem().(*models.ContainerUIDRange))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}

func (c *Context) applyMicroVMChange(ctx context.Context, tx *sql.Tx, ch *change.Entry) error {
	switch ch.GetChangeType() {
	case change.Added:
		return c.microVms.ExecuteInsert(ctx, tx, ch.GetItem().(*models.MicroVM))

	case change.Updated:
		return c.microVms.ExecuteUpdate(ctx, tx, ch.GetItem().(*models.MicroVM))

	case change.Deleted:
		return c.microVms.ExecuteDelete(ctx, tx, ch.GetItem().(*models.MicroVM))

	default:
		return fmt.Errorf("unsupported change type: %d", ch.GetChangeType())
	}
}
