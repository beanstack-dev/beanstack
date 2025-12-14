package orchestration

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/repositories"
	"context"
	"fmt"
	"path"
	"sync"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type Orchestrator interface {
	ReconcileInstance(ctx context.Context, id uuid.UUID) error
}

type orchestrator struct {
	dbContextFactory db.Factory
	drivers          map[uuid.UUID]driver.Driver

	config OrchestratorConfiguration

	mu sync.RWMutex
}

type OrchestratorConfiguration struct {
	OvmfFirmwarePath         string
	OvmfVarsPath             string
	InstanceStorageDirectory string
	ImageStorageDirectory    string
}

func NewOrchestrator(dbContextFactory db.Factory, config OrchestratorConfiguration) Orchestrator {
	return &orchestrator{
		dbContextFactory: dbContextFactory,
		config:           config,
		drivers:          make(map[uuid.UUID]driver.Driver),
	}
}

func (o *orchestrator) makeDriver(ctx context.Context, id uuid.UUID) (driver.Driver, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	dbContext, err := o.dbContextFactory.NewDbContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().First(ctx, repositories.NewInstanceFilter().WithId(id))
	if err != nil {
		return nil, err
	}

	config := driver.MachineConfiguration{
		Id:                 id,
		StoragePath:        path.Join(o.config.InstanceStorageDirectory, id.String()),
		ImageSourcePath:    path.Join(o.config.ImageStorageDirectory, instance.GetImageHash()),
		FirmwareSourcePath: o.config.OvmfFirmwarePath,
		NvramSourcePath:    o.config.OvmfVarsPath,
		CpuCount:           instance.GetCpuCount(),
		MemorySize:         instance.GetRamBytes(),
		DiskSize:           instance.GetDiskBytes(),
		NetworkInterfaces:  nil,
		Volumes:            nil,
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	d, ok := o.drivers[id]
	if ok {
		return d, nil
	}

	d, err = driver.New(config)
	if err != nil {
		return d, fmt.Errorf("creating driver: %w", err)
	}

	o.drivers[id] = d
	return d, nil
}

func (o *orchestrator) ReconcileInstance(ctx context.Context, id uuid.UUID) error {
	o.mu.RLock()
	d, ok := o.drivers[id]
	o.mu.RUnlock()

	var err error

	if !ok {
		d, err = o.makeDriver(ctx, id)
		if err != nil {
			return fmt.Errorf("making driver: %w", err)
		}
	}

	dbContext, err := o.dbContextFactory.NewDbContext(ctx)
	if err != nil {
		return fmt.Errorf("creating db context: %w", err)
	}

	instance, err := dbContext.Instances().Find(ctx, id)
	if err != nil {
		return fmt.Errorf("finding instance: %w", err)
	}

	if instance.GetState() == repositories.InstanceStateRunning {
		if d.GetState() == driver.Running {
			// TODO: maybe rescale
			return nil
		} else if d.GetState() == driver.Stopped {
			o.EnsureImage

			err := d.Start()
			if err != nil {
				return fmt.Errorf("starting instance: %w", err)
			}

			return nil
		} else {
			// TODO: figure out what to do
			return nil
		}
	} else if instance.GetState() == repositories.InstanceStateStopped {
		if d.GetState() == driver.Running {
			err := d.Stop()
			if err != nil {
				return fmt.Errorf("stopping instance: %w", err)
			}

			return nil
		} else if d.GetState() == driver.Stopped {
			// do nothing
			return nil
		} else {
			// TODO: figure out what to do
			return nil
		}
	} else {
		// TODO: figure out what to do
		return nil
	}

}
