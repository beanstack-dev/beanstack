package manager

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path"
	"slices"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
	"github.com/vishvananda/netlink"
)

type ReconcileInstanceRequest struct {
	Id           uuid.UUID
	CpuCores     uint32
	RamBytes     uint64
	DiskBytes    uint64
	ReadonlyDisk bool
	ImageHash    string
	Networks     []ReconcileInstanceRequestNetwork
	Volumes      []ReconcileInstanceRequestVolume
	State        types.VmState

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

func (m *manager) configureNetworkAdapter(network ReconcileInstanceRequestNetwork, instanceId uuid.UUID) error {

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
	cancel context.CancelFunc
}

func (m *manager) ScheduleInstance(request ReconcileInstanceRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	activeReconciliation, hasActive := m.activeReconciliations[request.Id]
	if hasActive {
		// TODO: under certain circumstances (e.g. delete, maybe force stop, maybe even others), the active reconciliation should be cancelled and the new one started immediately
		_ = activeReconciliation

		// it is fine to overwrite whatever reconciliation was queued previously, since it has not started yet
		m.queuedReconciliations[request.Id] = request
	} else {
		m.startReconciliation(request)
	}

	return nil
}

// startReconciliation must be called from a context where mu is locked
func (m *manager) startReconciliation(request ReconcileInstanceRequest) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &reconciliation{
		cancel: cancel,
	}

	m.activeReconciliations[request.Id] = r

	go func() {
		// ensure that the context is cleaned up
		defer r.cancel()

		err := m.runReconciliation(ctx, request)
		if err != nil {
			// TODO: proper logging and signalling to the agent
			fmt.Printf("reconciliation failed: %v", err)
		}

		// check if there is another reconciliation queued for the same instance and run it
		m.mu.RLock()
		_, ok := m.queuedReconciliations[request.Id]
		m.mu.RUnlock()

		if !ok {
			return
		}

		m.mu.Lock()
		defer m.mu.Unlock()

		scheduled, ok := m.queuedReconciliations[request.Id]
		if !ok {
			return
		}

		delete(m.queuedReconciliations, request.Id)
		m.startReconciliation(scheduled)
	}()
}

func (m *manager) runReconciliation(ctx context.Context, request ReconcileInstanceRequest) error {
	d, err := m.getDriver(ctx, request.Id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	err = m.ensureNoErrorState(d)
	if err != nil {
		return err
	}

	err = m.ensureInstanceCreated(d, request)
	if err != nil {
		return err
	}

	switch request.State {
	case types.VmStateRunning:
		err := m.ensureInstanceRunning(d, request)
		if err != nil {
			return err
		}

	case types.VmStateStopped:
		err := m.ensureInstanceStopped(d, request)
		if err != nil {
			return err
		}

	case types.VmStateDeleted:
		err := m.ensureInstanceDeleted(d, request)
		if err != nil {
			return err
		}

	default:
		return fmt.Errorf("unsupported state: %s", request.State)
	}

	return nil
}

func (m *manager) ensureInstanceRunning(d driver.Driver, request ReconcileInstanceRequest) error {
	instanceState := d.GetStatus()

	var volumes []driver.Volume
	for _, v := range request.Volumes {
		volumes = append(volumes, driver.NewCephVolume(driver.DiskId(v.Serial), v.Pool, v.Name))
	}

	var networks []driver.NetworkAdapter
	for _, n := range request.Networks {
		networks = append(networks, driver.NewTapNetworkAdapter(n.AdapterName, n.MacAddress))
	}

	switch instanceState {
	case driver.Running:
		var errs []error
		err := d.SetCPUs(request.CpuCores)
		if err != nil {
			errs = append(errs, err)
		}
		err = d.SetMemory(request.RamBytes)
		if err != nil {
			errs = append(errs, err)
		}

		volumeErrs := m.ensureVolumes(d, volumes)
		errs = append(errs, volumeErrs...)

		networkErrs := m.ensureNetworks(d, networks)
		errs = append(errs, networkErrs...)

		if len(errs) > 0 {
			return fmt.Errorf("configuring instance resources: %w", errors.Join(errs...))
		}

	case driver.Stopped, driver.Paused:
		err := d.Start(driver.StartOptions{
			CpuCount:     request.CpuCores,
			MemorySize:   request.RamBytes,
			DiskSize:     request.DiskBytes,
			ReadonlyDisk: request.ReadonlyDisk,
			CloudInit: driver.CloudInit{
				Meta:    request.CloudInitMeta,
				Network: request.CloudInitNetwork,
				Vendor:  request.CloudInitVendor,
				User:    request.CloudInitUser,
			},
			Volumes:         volumes,
			NetworkAdapters: networks,
			VsockCid:        0,
		})
		if err != nil {
			return fmt.Errorf("starting instance: %w", err)
		}

	default:
		return fmt.Errorf("instance in unexpected state: %s", instanceState)
	}

	return nil
}

func (m *manager) ensureNetworks(d driver.Driver, networks []driver.NetworkAdapter) []error {
	var errs []error

	networkAdapterNames, err := d.GetNetworkAdapterNames()
	if err != nil {
		errs = append(errs, err)
		return errs
	}

	for _, network := range networkAdapterNames {
		if slices.ContainsFunc(networks, func(desiredNetwork driver.NetworkAdapter) bool {
			return desiredNetwork.Name() == network
		}) {
			continue
		}

		err := d.DetachNetworkAdapter(network)
		if err != nil {
			errs = append(errs, err)
		}
	}

	for _, network := range networks {
		if slices.Contains(networkAdapterNames, network.Name()) {
			continue
		}

		err := d.AttachNetworkAdapter(network)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}

func (m *manager) ensureVolumes(d driver.Driver, volumes []driver.Volume) []error {
	var errs []error

	volumeIdentifiers, err := d.GetVolumeIdentifiers()
	if err != nil {
		errs = append(errs, err)
		return errs
	}

	for _, diskIdentifier := range volumeIdentifiers {
		if slices.ContainsFunc(volumes, func(desiredVolume driver.Volume) bool {
			return desiredVolume.Id() == diskIdentifier
		}) {
			continue
		}

		err := d.DetachVolume(diskIdentifier)
		if err != nil {
			errs = append(errs, err)
		}
	}

	for _, volume := range volumes {
		if slices.Contains(volumeIdentifiers, volume.Id()) {
			continue
		}

		err := d.AttachVolume(volume)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}

func (m *manager) ensureInstanceStopped(d driver.Driver, request ReconcileInstanceRequest) error {
	instanceState := d.GetStatus()

	switch instanceState {
	case driver.Stopped:
		return nil

	case driver.Running, driver.Paused:
		err := d.Stop()
		if err != nil {
			return fmt.Errorf("stopping instance: %w", err)
		}

	default:
		return fmt.Errorf("instance in unexpected state: %s", instanceState)
	}

	return nil
}

func (m *manager) ensureInstanceDeleted(d driver.Driver, request ReconcileInstanceRequest) error {
	switch d.GetStatus() {
	case driver.Uninitialized:
		return nil

	case driver.Running, driver.Paused:
		err := m.ensureInstanceStopped(d, request)
		if err != nil {
			return fmt.Errorf("stopping instance: %w", err)
		}

	case driver.Stopped:
		break

	default:
		return fmt.Errorf("instance in unexpected state: %s", d.GetStatus())
	}

	if d.GetStatus() != driver.Stopped {
		return fmt.Errorf("instance in unexpected state, expected it to be stopped: %s", d.GetStatus())
	}

	// stop serial proxy if running
	err := m.StopTerminalServer(request.Id)
	if err != nil {
		return fmt.Errorf("stopping serial proxy: %w", err)
	}

	// delete storage and runtime directories
	var deleteErrors []error

	err = os.RemoveAll(m.getStorageDirectory(request.Id))
	if err != nil {
		deleteErrors = append(deleteErrors, fmt.Errorf("deleting storage directory: %w", err))
	}

	err = os.RemoveAll(m.getRuntimeDirectory(request.Id))
	if err != nil {
		deleteErrors = append(deleteErrors, fmt.Errorf("deleting runtime directory: %w", err))
	}

	if len(deleteErrors) > 0 {
		return errors.Join(deleteErrors...)
	}

	return nil
}

func (m *manager) ensureNoErrorState(d driver.Driver) error {
	instanceState := d.GetStatus()

	if instanceState == driver.Error {
		return fmt.Errorf("instance in error state")
	}

	if instanceState == driver.Unknown {
		return fmt.Errorf("instance in unknown state")
	}

	return nil
}

func (m *manager) ensureInstanceCreated(d driver.Driver, request ReconcileInstanceRequest) error {
	_ = os.MkdirAll(m.getStorageDirectory(request.Id), 0o755)
	_ = os.MkdirAll(m.getRuntimeDirectory(request.Id), 0755)

	if request.State == types.VmStateDeleted {
		return nil
	}

	if d.GetStatus() == driver.Uninitialized {
		err := d.Create(driver.CreateOptions{
			ImageSourcePath:   path.Join(m.imageStorageDirectory, request.ImageHash+".qcow2"),
			ImageSourceFormat: "qcow2",
		})
		if err != nil {
			return fmt.Errorf("creating instance: %w", err)
		}
	}

	return nil
}

func (m *manager) getStorageDirectory(instanceId uuid.UUID) string {
	return path.Join(m.instanceStorageDirectory, instanceId.String())
}

func (m *manager) getRuntimeDirectory(instanceId uuid.UUID) string {
	return path.Join(m.instanceRuntimeDirectory, instanceId.String())
}

func (m *manager) getDriver(_ context.Context, instanceId uuid.UUID) (driver.Driver, error) {
	m.mu.RLock()
	d, ok := m.drivers[instanceId]
	m.mu.RUnlock()

	if ok {
		return d, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	d, ok = m.drivers[instanceId]
	if ok {
		return d, nil
	}

	d, err := driver.New(driver.Options{
		SystemId:         instanceId,
		StorageDirectory: m.getStorageDirectory(instanceId),
		RuntimeDirectory: m.getRuntimeDirectory(instanceId),
		QemuPath:         "/usr/bin/qemu-system-x86_64",
		Logger:           &logger{},
		PidFdWaiter:      m.pidfdWaiter,
	})
	if err != nil {
		return nil, fmt.Errorf("creating driver: %w", err)
	}

	m.drivers[instanceId] = d
	return d, nil
}

type logger struct{}

func (l *logger) Logf(format string, v ...interface{}) {
	logging.Logger.Infof(format, v...)
}
