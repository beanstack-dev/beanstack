package reconciler

import (
	"beanstack/internal/agent/db"
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/shared/types"
	"context"
	"fmt"
	"net"
	"os"
	"path"
	"sync"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
)

type ReconcileInstanceRequest struct {
	Id        uuid.UUID
	CpuCores  uint32
	RamBytes  uint64
	DiskBytes uint64
	ImageHash string
	Networks  []ReconcileInstanceRequestNetwork
	State     types.InstanceState
}

type ReconcileInstanceRequestNetwork struct {
	AdapterName string
	MacAddress  net.HardwareAddr
	Vni         int
	BridgeName  string
}

type Reconciler interface {
	ScheduleInstance(instance ReconcileInstanceRequest) error
}

type reconciler struct {
	dbContextFactory db.Factory
	drivers          map[uuid.UUID]driver.Driver

	activeReconciliations    map[uuid.UUID]*reconciliation
	scheduledReconciliations map[uuid.UUID]ReconcileInstanceRequest

	instanceStorageDirectory string
	imageStorageDirectory    string
	ovmfFirmwarePath         string
	ovmfVarsPath             string

	mu sync.RWMutex
}

var Instance Reconciler

func Init(config config.Config) {
	Instance = &reconciler{
		instanceStorageDirectory: config.InstanceStorageDirectory,
		imageStorageDirectory:    config.ImageStorageDirectory,
		ovmfFirmwarePath:         config.OvmfFirmwarePath,
		ovmfVarsPath:             config.OvmfVarsPath,
		drivers:                  make(map[uuid.UUID]driver.Driver),
		activeReconciliations:    make(map[uuid.UUID]*reconciliation),
		scheduledReconciliations: make(map[uuid.UUID]ReconcileInstanceRequest),
	}
}

type reconciliation struct {
	request ReconcileInstanceRequest
	cancel  context.CancelFunc
}

func (o *reconciler) ScheduleInstance(request ReconcileInstanceRequest) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	activeReconciliation, hasActive := o.activeReconciliations[request.Id]
	if hasActive {
		// TODO: under certain circumstances (e.g. delete, maybe force stop, maybe even others), the active reconciliation should be cancelled and the new one started immediately
		_ = activeReconciliation
		o.scheduledReconciliations[request.Id] = request
	} else {
		ctx, cancel := context.WithCancel(context.Background())
		r := &reconciliation{
			cancel: cancel,
		}

		o.activeReconciliations[request.Id] = r

		go func() {
			// ensure that the context is cleaned up
			defer r.cancel()
			err := o.run(ctx, request)
			if err != nil {
				// TODO: proper logging and signalling to the agent
				fmt.Printf("reconciliation failed: %v", err)
			}
		}()
	}

	return nil
}

func (o *reconciler) run(ctx context.Context, request ReconcileInstanceRequest) error {
	o.mu.RLock()
	d, ok := o.drivers[request.Id]
	o.mu.RUnlock()

	var err error
	if !ok {
		d, err = o.makeDriver(ctx, request)
		if err != nil {
			return fmt.Errorf("making driver: %w", err)
		}
	}

	if request.State != types.InstanceStateDeleted && d.GetState() == driver.Uninitialized {

		// TODO: ensure the bridge exists, and the tap adapter exists and is joined on the bridge
		// or do that every time? unsure
		// if any of them don't exist but the driver state isn't uninitialised then that should be a bug, or someone fucked around with the networks manually?
		// actually no, a reboot would also do that
		// so we do it every time presumably
		// or perhaps on driver creation after all?
		// or in a separate step
		// hmmmmm
		// how do we recover on restart/reboot anyways?

		err = os.MkdirAll(path.Join(o.instanceStorageDirectory, request.Id.String()), os.ModePerm)
		if err != nil {
			return fmt.Errorf("creating instance storage directory: %w", err)
		}

		err = d.Create()
		if err != nil {
			return fmt.Errorf("creating instance: %w", err)
		}
	}

	if request.State == types.InstanceStateRunning {
		if d.GetState() == driver.Running {
			// TODO: maybe rescale
			return nil
		} else if d.GetState() == driver.Stopped {
			err = d.Start()
			if err != nil {
				return fmt.Errorf("starting instance: %w", err)
			}

			return nil
		} else {
			// TODO: figure out what to do
			return nil
		}
	} else if request.State == types.InstanceStateStopped {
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

func (o *reconciler) makeDriver(ctx context.Context, request ReconcileInstanceRequest) (driver.Driver, error) {
	networkInterfaces := make([]driver.NetworkInterface, 0, len(request.Networks))
	for _, network := range request.Networks {
		networkInterfaces = append(networkInterfaces, driver.NewTapNetworkInterface(network.AdapterName, network.MacAddress))
	}

	machineConfig := driver.MachineConfiguration{
		Id:                 request.Id,
		StoragePath:        path.Join(o.instanceStorageDirectory, request.Id.String()),
		ImageSourcePath:    path.Join(o.imageStorageDirectory, request.ImageHash+".qcow2"),
		FirmwareSourcePath: o.ovmfFirmwarePath,
		NvramSourcePath:    o.ovmfVarsPath,
		CpuCount:           request.CpuCores,
		MemorySize:         request.RamBytes,
		DiskSize:           request.DiskBytes,
		NetworkInterfaces:  networkInterfaces,
		Volumes:            nil,
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	d, ok := o.drivers[request.Id]
	if ok {
		return d, nil
	}

	d, err := driver.New(machineConfig)
	if err != nil {
		return d, fmt.Errorf("creating driver: %w", err)
	}

	o.drivers[request.Id] = d
	return d, nil
}
