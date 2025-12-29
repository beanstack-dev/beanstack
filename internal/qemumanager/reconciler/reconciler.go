package reconciler

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"sync"

	"beanstack/internal/agent/db"
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/shared/types"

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
	State     types.InstanceState

	CloudInitVendor  string
	CloudInitMeta    string
	CloudInitUser    string
	CloudInitNetwork string
}

type ReconcileInstanceRequestNetwork struct {
	AdapterName      string
	MacAddress       net.HardwareAddr
	Vni              int
	BridgeName       string
	VxlanAdapterName string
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
	qemuPath                 string
	ovmfFirmwarePath         string
	ovmfVarsPath             string
	vxlanSourceAddress       net.IP
	vxlanPort                int

	mu sync.RWMutex
}

var Instance Reconciler

func Init(config config.Config) {
	Instance = &reconciler{
		instanceStorageDirectory: config.InstanceStorageDirectory,
		imageStorageDirectory:    config.ImageStorageDirectory,
		qemuPath:                 config.QemuPath,
		ovmfFirmwarePath:         config.OvmfFirmwarePath,
		ovmfVarsPath:             config.OvmfVarsPath,
		drivers:                  make(map[uuid.UUID]driver.Driver),
		activeReconciliations:    make(map[uuid.UUID]*reconciliation),
		scheduledReconciliations: make(map[uuid.UUID]ReconcileInstanceRequest),
		vxlanPort:                config.VxlanPort,
		vxlanSourceAddress:       net.ParseIP(config.VxlanSourceAddress),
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

func (o *reconciler) makeDriver(_ context.Context, request ReconcileInstanceRequest) (driver.Driver, error) {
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
		CloudInit: driver.CloudInitData{
			Vendor:  request.CloudInitVendor,
			Meta:    request.CloudInitMeta,
			User:    request.CloudInitUser,
			Network: request.CloudInitNetwork,
		},
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	d, ok := o.drivers[request.Id]
	if ok {
		return d, nil
	}

	d, err := driver.New(o.qemuPath, machineConfig)
	if err != nil {
		return d, fmt.Errorf("creating driver: %w", err)
	}

	o.drivers[request.Id] = d
	return d, nil
}

func (o *reconciler) configureNetworkAdapter(network ReconcileInstanceRequestNetwork, instanceId uuid.UUID) error {
	err := o.configureVxlan(network.BridgeName, network.VxlanAdapterName, network.Vni)
	if err != nil {
		return fmt.Errorf("configuring bridge: %w", err)
	}

	_, err = netlink.LinkByName(network.AdapterName)
	if err != nil {
		var notFound netlink.LinkNotFoundError
		if !errors.As(err, &notFound) {
			return fmt.Errorf("getting tap: %w", err)
		}

		linkAttrs := netlink.NewLinkAttrs()
		linkAttrs.Name = network.AdapterName
		linkAttrs.Alias = fmt.Sprintf("network %d on VM %s", network.Vni, instanceId)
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

	if tap.Attrs().MasterIndex != bridge.Attrs().Index {
		err := netlink.LinkSetMaster(tap, bridge)
		if err != nil {
			return fmt.Errorf("error joining tap to bridge: %w", err)
		}

	}

	return nil
}

func (o *reconciler) configureVxlan(bridgeName string, vxlanName string, vni int) error {
	_, err := netlink.LinkByName(bridgeName)
	if err != nil {
		var notFound netlink.LinkNotFoundError
		if !errors.As(err, &notFound) {
			return fmt.Errorf("getting bridge: %w", err)
		}

		linkAttrs := netlink.NewLinkAttrs()
		linkAttrs.Name = bridgeName
		linkAttrs.Alias = fmt.Sprintf("bridge for network %d", vni)
		linkAttrs.Flags |= net.FlagUp

		err := netlink.LinkAdd(&netlink.Bridge{
			LinkAttrs: linkAttrs,
		})
		if err != nil {
			return fmt.Errorf("creating bridge: %w", err)
		}
	}

	_, err = netlink.LinkByName(vxlanName)
	if err != nil {
		var notFound netlink.LinkNotFoundError
		if !errors.As(err, &notFound) {
			return fmt.Errorf("getting vxlan adapter: %w", err)
		}

		linkAttrs := netlink.NewLinkAttrs()
		linkAttrs.Name = vxlanName
		linkAttrs.Alias = fmt.Sprintf("vxlan for network %d", vni)
		linkAttrs.Flags |= net.FlagUp

		err := netlink.LinkAdd(&netlink.Vxlan{
			LinkAttrs: linkAttrs,
			VxlanId:   vni,
			SrcAddr:   o.vxlanSourceAddress,
			Port:      o.vxlanPort,
		})
		if err != nil {
			return fmt.Errorf("creating vxlan adapter: %w", err)
		}
	}

	bridge, err := netlink.LinkByName(bridgeName)
	if err != nil {
		return fmt.Errorf("getting bridge: %w", err)
	}

	vxlan, err := netlink.LinkByName(vxlanName)
	if err != nil {
		return fmt.Errorf("getting tap: %w", err)
	}

	if vxlan.Attrs().MasterIndex != bridge.Attrs().Index {
		err := netlink.LinkSetMaster(vxlan, bridge)
		if err != nil {
			return fmt.Errorf("error joining vxlan to bridge: %w", err)
		}
	}

	return nil
}
