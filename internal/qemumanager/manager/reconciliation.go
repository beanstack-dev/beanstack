package manager

import (
	"beanstack/internal/shared/types"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
	"github.com/vishvananda/netlink"
)

type ReconcileInstanceRequest struct {
	Id        uuid.UUID
	CpuCores  uint32
	RamBytes  uint64
	DiskBytes uint64
	ImageHash string
	Networks  []ReconcileInstanceRequestNetwork
	Volumes   []ReconcileInstanceRequestVolume
	State     types.InstanceState

	CloudInitMeta    string
	CloudInitNetwork string
	CloudInitVendor  string
	CloudInitUser    string
}

type ReconcileInstanceRequestNetwork struct {
	AdapterName string
	MacAddress  net.HardwareAddr
	BridgeName  string
}

type ReconcileInstanceRequestVolume struct {
	Serial string
	Pool   string
	Name   string
}

func (o *manager) configureNetworkAdapter(network ReconcileInstanceRequestNetwork, instanceId uuid.UUID) error {

	_, err := netlink.LinkByName(network.AdapterName)
	if err != nil {
		var notFound netlink.LinkNotFoundError
		if !errors.As(err, &notFound) {
			return fmt.Errorf("getting tap: %w", err)
		}

		linkAttrs := netlink.NewLinkAttrs()
		linkAttrs.Name = network.AdapterName
		err := netlink.LinkAdd(&netlink.Tuntap{
			LinkAttrs:  linkAttrs,
			Mode:       netlink.TUNTAP_MODE_TAP,
			Flags:      netlink.TUNTAP_MULTI_QUEUE_DEFAULTS,
			NonPersist: false,
		})
		if err != nil {
			return fmt.Errorf("creating tap: %w", err)
		}
	}

	bridge, err := netlink.LinkByName(network.BridgeName)
	if err != nil {
		return fmt.Errorf("getting bridge: %w", err)
	}

	tap, err := netlink.LinkByName(network.AdapterName)
	if err != nil {
		return fmt.Errorf("getting tap: %w", err)
	}

	err = netlink.LinkSetUp(tap)
	if err != nil {
		return fmt.Errorf("bringing tap up: %w", err)
	}

	if tap.Attrs().MasterIndex != bridge.Attrs().Index {
		err := netlink.LinkSetMaster(tap, bridge)
		if err != nil {
			return fmt.Errorf("error joining tap to bridge: %w", err)
		}

	}

	return nil
}

type reconciliation struct {
	request ReconcileInstanceRequest
	cancel  context.CancelFunc
}

func (o *manager) ScheduleInstance(request ReconcileInstanceRequest) error {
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
			err := o.runReconciliation(ctx, request)
			if err != nil {
				// TODO: proper logging and signalling to the agent
				fmt.Printf("reconciliation failed: %v", err)
			}
		}()
	}

	return nil
}

func (o *manager) runReconciliation(ctx context.Context, request ReconcileInstanceRequest) error {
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

	if request.State == types.InstanceStateDeleted {
		// TODO: delete instance
		// remove the TAP adapters of the instance
		// remove the bridges of those adapters if they are now empty?
	}

	for _, network := range request.Networks {
		err := o.configureNetworkAdapter(network, request.Id)
		if err != nil {
			return fmt.Errorf("configuring network adapter: %w", err)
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
		switch {
		case d.GetState() == driver.Running:
			return nil
		case d.GetState() == driver.Stopped:
			err = d.Start()
			if err != nil {
				return fmt.Errorf("starting instance: %w", err)
			}
			return nil
		default:
			return nil
		}
	} else if request.State == types.InstanceStateStopped {
		switch {
		case d.GetState() == driver.Running:
			err := d.Stop()
			if err != nil {
				return fmt.Errorf("stopping instance: %w", err)
			}
			return nil
		case d.GetState() == driver.Stopped:
			return nil
		default:
			return nil
		}
	} else {
		// TODO: figure out what to do
		return nil
	}
}

func (o *manager) makeDriver(_ context.Context, request ReconcileInstanceRequest) (driver.Driver, error) {
	networkInterfaces := make([]driver.NetworkInterface, 0, len(request.Networks))
	for _, network := range request.Networks {
		networkInterfaces = append(networkInterfaces, driver.NewTapNetworkInterface(network.AdapterName, network.MacAddress))
	}

	volumes := make([]driver.Volume, 0, len(request.Volumes))
	for _, volume := range request.Volumes {
		volumes = append(volumes, driver.NewCephVolume(volume.Serial, volume.Pool, volume.Name))
	}

	machineConfig := driver.MachineConfiguration{
		Id:                 request.Id,
		StorageDirectory:   path.Join(o.instanceStorageDirectory, request.Id.String()),
		RuntimeDirectory:   path.Join(o.instanceRuntimeDirectory, request.Id.String()),
		ImageSourcePath:    path.Join(o.imageStorageDirectory, request.ImageHash+".qcow2"),
		FirmwareSourcePath: o.ovmfFirmwarePath,
		NvramSourcePath:    o.ovmfVarsPath,
		CpuCount:           request.CpuCores,
		MemorySize:         request.RamBytes,
		DiskSize:           request.DiskBytes,
		NetworkInterfaces:  networkInterfaces,
		Volumes:            volumes,
		CloudInit: driver.CloudInitData{
			Meta:    request.CloudInitMeta,
			Network: request.CloudInitNetwork,
			Vendor:  request.CloudInitVendor,
			User:    request.CloudInitUser,
		},
		VsockCid: 3,
	}

	err := os.MkdirAll(path.Join(o.instanceRuntimeDirectory, request.Id.String()), os.ModePerm)
	if err != nil {
		return nil, fmt.Errorf("creating instance runtime directory: %w", err)
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	d, ok := o.drivers[request.Id]
	if ok {
		return d, nil
	}

	d, err = driver.New(o.qemuPath, machineConfig)
	if err != nil {
		return d, fmt.Errorf("creating driver: %w", err)
	}

	o.drivers[request.Id] = d
	return d, nil
}
