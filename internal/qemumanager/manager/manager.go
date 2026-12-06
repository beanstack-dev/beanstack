package manager

import (
	"beanstack/internal/qemumanager/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"
	"os"
	"path"
	"sync"

	"github.com/The127/go-clock"
	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/driver"
	"github.com/gwenya/qemu-driver/systemd"
)

type Manager interface {
	StartTerminalServer(ctx context.Context, instanceID uuid.UUID) error
	CreateVM(ctx context.Context, opts CreateVMOptions) error
	ModifyVM(ctx context.Context, opts ModifyVMOptions) error
	StartVM(ctx context.Context, id uuid.UUID, volumes []VolumeOptions) error
	StopVM(ctx context.Context, id uuid.UUID) error
	RestartVM(ctx context.Context, id uuid.UUID) error
	DeleteVM(ctx context.Context, id uuid.UUID) error
	ListVMStates(ctx context.Context) []VMStateInfo
}

type VMStateInfo struct {
	ID    uuid.UUID
	State driver.Status
}

type CreateVMOptions struct {
	ID           uuid.UUID
	CPUCores     uint32
	RAMBytes     uint64
	DiskBytes    uint64
	ReadonlyDisk bool
	Image        string
	Networks     []NetworkOptions
	Volumes      []VolumeOptions
	CloudInit    CloudInitOptions
	SerialNumber string
}

type ModifyVMOptions struct {
	ID           uuid.UUID
	CPUCores     uint32
	RAMBytes     uint64
	DiskBytes    uint64
	ReadonlyDisk bool
	Networks     []NetworkOptions
	Volumes      []VolumeOptions
	CloudInit    CloudInitOptions
}

type NetworkOptions struct {
	AdapterName string
	MacAddress  net.HardwareAddr
}

type VolumeOptions struct {
	Serial string
	Path   string
}

type CloudInitOptions struct {
	Vendor  string
	Meta    string
	User    string
	Network string
}

type vmConfig struct {
	cpuCores     uint32
	ramBytes     uint64
	diskBytes    uint64
	readonlyDisk bool
	networks     []NetworkOptions
	volumes      []VolumeOptions
	cloudInit    CloudInitOptions
	serialNumber string
}

type manager struct {
	clock        clock.Service
	drivers      map[uuid.UUID]driver.Driver
	vms          map[uuid.UUID]vmConfig
	sdWaiter     systemd.Waiter
	eventHandler EventHandler

	terminalServerAgentAPI       string
	terminalServerExecutablePath string
	instanceStorageDirectory     string
	instanceRuntimeDirectory     string
	qemuPath                     string
	ovmfFirmwarePath             string
	ovmfVarsPath                 string

	mu sync.RWMutex
}

var Instance Manager

func Init(config config.Config, clk clock.Service, eventHandler EventHandler) {
	waiter, err := systemd.NewWaiter("beanstack-qemu-")
	if err != nil {
		panic(fmt.Errorf("failed to create systemd waiter: %w", err))
	}

	Instance = &manager{
		clock:                        clk,
		terminalServerAgentAPI:       config.TerminalServerAgentAPI,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,
		instanceStorageDirectory:     config.InstanceStorageDirectory,
		instanceRuntimeDirectory:     config.InstanceRuntimeDirectory,
		qemuPath:                     config.QemuPath,
		ovmfFirmwarePath:             config.OvmfFirmwarePath,
		ovmfVarsPath:                 config.OvmfVarsPath,
		drivers:                      make(map[uuid.UUID]driver.Driver),
		vms:                          make(map[uuid.UUID]vmConfig),
		sdWaiter:                     waiter,
		eventHandler:                 eventHandler,
	}
}

func (m *manager) CreateVM(ctx context.Context, opts CreateVMOptions) error {
	d, err := m.getDriver(ctx, opts.ID)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	if d.GetStatus() != driver.Uninitialized {
		return fmt.Errorf("vm is already created")
	}

	err = os.MkdirAll(m.getStorageDirectory(opts.ID), 0o755)
	if err != nil {
		return fmt.Errorf("creating instance storage directory")
	}

	err = d.Create(driver.CreateOptions{
		ImageSourcePath:   opts.Image,
		ImageSourceFormat: "qcow2",
	})
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.vms[opts.ID] = vmConfig{
		cpuCores:     opts.CPUCores,
		ramBytes:     opts.RAMBytes,
		diskBytes:    opts.DiskBytes,
		readonlyDisk: opts.ReadonlyDisk,
		networks:     opts.Networks,
		volumes:      opts.Volumes,
		cloudInit:    opts.CloudInit,
		serialNumber: opts.SerialNumber,
	}

	return nil
}

func (m *manager) ModifyVM(ctx context.Context, opts ModifyVMOptions) error {
	_, err := m.getDriver(ctx, opts.ID)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.vms[opts.ID] = vmConfig{
		cpuCores:     opts.CPUCores,
		ramBytes:     opts.RAMBytes,
		diskBytes:    opts.DiskBytes,
		readonlyDisk: opts.ReadonlyDisk,
		networks:     opts.Networks,
		volumes:      opts.Volumes,
		cloudInit:    opts.CloudInit,
		serialNumber: m.vms[opts.ID].serialNumber,
	}

	return nil
}

func (m *manager) StartVM(ctx context.Context, id uuid.UUID, startVolumes []VolumeOptions) error {
	m.mu.Lock()

	cfg, ok := m.vms[id]
	if ok {
		cfg.volumes = startVolumes
		m.vms[id] = cfg
	}

	m.mu.Unlock()

	if !ok {
		return fmt.Errorf("unknown VM %s", id)
	}

	d, err := m.getDriver(ctx, id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	if d.GetStatus() != driver.Stopped {
		return fmt.Errorf("vm is not stopped")
	}

	err = os.MkdirAll(m.getRuntimeDirectory(id), 0o755)
	if err != nil {
		return fmt.Errorf("creating instance runtime directory")
	}

	volumes := make([]driver.Volume, 0, len(cfg.volumes))
	for _, volume := range cfg.volumes {
		volumes = append(volumes, driver.NewFileVolume(driver.DiskId(volume.Serial), volume.Path, false))
	}

	networks := make([]driver.NetworkAdapter, 0, len(cfg.networks))
	for _, network := range cfg.networks {
		networks = append(networks, driver.NewTapNetworkAdapter(network.AdapterName, network.MacAddress))
	}

	err = d.Start(driver.StartOptions{
		CpuCount:     cfg.cpuCores,
		MemorySize:   cfg.ramBytes,
		DiskSize:     cfg.diskBytes,
		ReadonlyDisk: cfg.readonlyDisk,
		CloudInit: driver.CloudInit{
			Vendor:  cfg.cloudInit.Vendor,
			Meta:    cfg.cloudInit.Meta,
			User:    cfg.cloudInit.User,
			Network: cfg.cloudInit.Network,
		},
		Volumes:         volumes,
		NetworkAdapters: networks,
		VsockCid:        0, // TODO
		OemStrings:      []string{cfg.serialNumber},
	})
	if err != nil {
		return fmt.Errorf("starting vm: %w", err)
	}

	return nil
}

func (m *manager) StopVM(ctx context.Context, id uuid.UUID) error {
	d, err := m.getDriver(ctx, id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	switch d.GetStatus() {
	case driver.Stopped, driver.Uninitialized:
		return nil
	}

	err = d.Stop()
	if err != nil {
		return fmt.Errorf("stopping VM: %w", err)
	}

	return nil
}

func (m *manager) RestartVM(ctx context.Context, id uuid.UUID) error {
	m.mu.RLock()
	cfg, ok := m.vms[id]
	m.mu.RUnlock()

	if !ok {
		return fmt.Errorf("unknown VM %s", id)
	}

	d, err := m.getDriver(ctx, id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	if d.GetStatus() != driver.Running {
		return fmt.Errorf("VM is not running")
	}

	err = d.Stop()
	if err != nil {
		return fmt.Errorf("stopping VM: %w", err)
	}

	status := d.GetStatus()

	if status != driver.Stopped {
		return fmt.Errorf("vm status is %s after stopping it", status)
	}

	volumes := make([]driver.Volume, 0, len(cfg.volumes))
	for _, volume := range cfg.volumes {
		volumes = append(volumes, driver.NewFileVolume(driver.DiskId(volume.Serial), volume.Path, false))
	}

	networks := make([]driver.NetworkAdapter, 0, len(cfg.networks))
	for _, network := range cfg.networks {
		networks = append(networks, driver.NewTapNetworkAdapter(network.AdapterName, network.MacAddress))
	}

	err = d.Start(driver.StartOptions{
		CpuCount:     cfg.cpuCores,
		MemorySize:   cfg.ramBytes,
		DiskSize:     cfg.diskBytes,
		ReadonlyDisk: cfg.readonlyDisk,
		CloudInit: driver.CloudInit{
			Vendor:  cfg.cloudInit.Vendor,
			Meta:    cfg.cloudInit.Meta,
			User:    cfg.cloudInit.User,
			Network: cfg.cloudInit.Network,
		},
		Volumes:         volumes,
		NetworkAdapters: networks,
		VsockCid:        0, // TODO
		OemStrings:      []string{cfg.serialNumber},
	})
	if err != nil {
		return fmt.Errorf("starting vm: %w", err)
	}

	return nil
}

func (m *manager) DeleteVM(ctx context.Context, id uuid.UUID) error {
	d, err := m.getDriver(ctx, id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	status := d.GetStatus()
	if status != driver.Stopped && status != driver.Uninitialized {
		return fmt.Errorf("VM is not stopped")
	}

	err = os.RemoveAll(m.getStorageDirectory(id))
	if err != nil {
		return fmt.Errorf("removing storage directory: %w", err)
	}

	err = os.RemoveAll(m.getRuntimeDirectory(id))
	if err != nil {
		return fmt.Errorf("removing runtime directory: %w", err)
	}

	err = d.Close()
	if err != nil {
		return fmt.Errorf("closing driver: %w", err)
	}

	m.mu.Lock()
	delete(m.vms, id)
	delete(m.drivers, id)
	m.mu.Unlock()

	return nil
}

func (m *manager) ListVMStates(ctx context.Context) []VMStateInfo {
	m.mu.RLock()

	ids := make([]uuid.UUID, 0, len(m.vms))
	for id := range m.vms {
		ids = append(ids, id)
	}

	m.mu.RUnlock()

	states := make([]VMStateInfo, 0, len(ids))

	for _, id := range ids {
		d, err := m.getDriver(ctx, id)
		if err != nil {
			states = append(states, VMStateInfo{ID: id, State: driver.Unknown})
			continue
		}

		states = append(states, VMStateInfo{ID: id, State: d.GetStatus()})
	}

	return states
}

func (m *manager) getDriver(_ context.Context, instanceID uuid.UUID) (driver.Driver, error) {
	m.mu.RLock()
	d, ok := m.drivers[instanceID]
	m.mu.RUnlock()

	if ok {
		return d, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	d, ok = m.drivers[instanceID]
	if ok {
		return d, nil
	}

	driverEvents := make(chan driver.Event)

	go func() {
		for {
			event := <-driverEvents

			switch event := event.(type) {
			case driver.StartedEvent:
				m.eventHandler.HandleEvent(VMStartedEvent{
					InstanceID: instanceID,
					Timestamp:  m.clock.Now(),
				})
			case driver.StoppedEvent:
				m.eventHandler.HandleEvent(VMStoppedEvent{
					InstanceID:     instanceID,
					Timestamp:      m.clock.Now(),
					GuestInitiated: event.Guest,
				})
			case driver.RestartedEvent:
				m.eventHandler.HandleEvent(VMRestartedEvent{
					InstanceID:     instanceID,
					Timestamp:      m.clock.Now(),
					GuestInitiated: event.Guest,
				})
			}
		}
	}()

	d, err := driver.New(
		driver.WithSystemId(instanceID),
		driver.WithStorageDirectory(m.getStorageDirectory(instanceID)),
		driver.WithRuntimeDirectory(m.getRuntimeDirectory(instanceID)),
		driver.WithQemuPath(m.qemuPath),
		driver.WithLogger(&logger{}),
		driver.WithSystemdStrategy(driver.SystemdStrategyOptions{
			UnitNamePrefix: "beanstack-qemu-",
			SELinuxContext: "system_u:system_r:svirt_t:s0",
		}, m.sdWaiter),
		driver.WithEventChannel(driverEvents),
	)
	if err != nil {
		return nil, fmt.Errorf("creating driver: %w", err)
	}

	m.drivers[instanceID] = d

	return d, nil
}

func (m *manager) getStorageDirectory(instanceID uuid.UUID) string {
	return path.Join(m.instanceStorageDirectory, instanceID.String())
}

func (m *manager) getRuntimeDirectory(instanceID uuid.UUID) string {
	return path.Join(m.instanceRuntimeDirectory, instanceID.String())
}

type logger struct{}

func (l *logger) Logf(format string, v ...interface{}) {
	logging.Logger.Infof(format, v...)
}
