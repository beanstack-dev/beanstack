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
}

type orchestrator struct {
	dbContextFactory db.Factory
	drivers          map[uuid.UUID]driver.Driver

	ovmfFirmwarePath string
	ovmfVarsPath     string

	instanceStorageDirectory string
	imageStorageDirectory    string

	mu sync.RWMutex
}

func NewOrchestrator(dbContextFactory db.Factory) Orchestrator {
	return &orchestrator{
		dbContextFactory: dbContextFactory,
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
		StoragePath:        path.Join(o.instanceStorageDirectory, id.String()),
		ImageSourcePath:    path.Join(o.imageStorageDirectory, instance.GetImageHash()),
		FirmwareSourcePath: o.ovmfFirmwarePath,
		NvramSourcePath:    o.ovmfVarsPath,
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

func (o *orchestrator) DoWhateverWithAnInstance(id uuid.UUID) {
	o.mu.RLock()
	d, ok := o.drivers[id]
	o.mu.RUnlock()

	ctx := context.TODO()

	var err error

	if !ok {
		d, err = o.makeDriver(ctx, id)
		if err != nil {
			panic(err) // TODO: error handling
		}
	}

	// if desired state == running
	//	if instance is running
	//	  maybe rescale
	//	if not running
	//	  start
	// if desired state == stopped
	//   if instance is running
	//     stop
	//   if not running
	//     do nothing
	// if desired state == deleted
	//   delete
	// if desired state == restarted
	//   figure out later lmao

	if d.IsRunning() {

	} else {

	}
}
