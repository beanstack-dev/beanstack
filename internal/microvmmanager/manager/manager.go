package manager

import (
	"beanstack/internal/microvmmanager/config"
	"beanstack/internal/microvmmanager/driver"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"
	"os"
	"path"
	"sync"

	"github.com/The127/go-clock"
	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/systemd"
)

type Manager interface {
	StartTerminalServer(ctx context.Context, vmID uuid.UUID) error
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

type CloudInitOptions struct {
	Meta    string
	Vendor  string
	User    string
	Network string
}

type InitMode string

const (
	InitModeImage     InitMode = "image"
	InitModeBeanstack InitMode = "beanstack"
)

type CreateVMOptions struct {
	ID            uuid.UUID
	CPUCores      uint32
	RAMBytes      uint64
	DiskBytes     uint64
	ReadonlyDisk  bool
	Kernel        string
	InitMode      InitMode
	CloudInit     CloudInitOptions
	ImageMetadata string
	Image         string
	Networks      []NetworkOptions
	SerialNumber  string
}

type ModifyVMOptions struct {
	ID           uuid.UUID
	CPUCores     uint32
	RAMBytes     uint64
	DiskBytes    uint64
	ReadonlyDisk bool
	Networks     []NetworkOptions
}

type NetworkOptions struct {
	AdapterName string
	MacAddress  net.HardwareAddr
}

type VolumeOptions struct {
	Serial string
	Path   string
}

type vmConfig struct {
	cpuCores      uint32
	ramBytes      uint64
	diskBytes     uint64
	readonlyDisk  bool
	volumes       []VolumeOptions
	kernel        string
	initMode      InitMode
	cloudInit     CloudInitOptions
	imageMetadata string
	networks      []NetworkOptions
	serialNumber  string
}

const (
	baseCmdline      = "console=ttyS0"
	imageInitCmdline = baseCmdline + " root=/dev/vda rw"

	SerialNumberCmdlineKey = "beanstack.serial"
)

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
	cloudHypervisorPath          string
	guestInitramfsPath           string

	mu sync.RWMutex
}

var Instance Manager

func Init(config config.Config, clk clock.Service, eventHandler EventHandler) {
	waiter, err := systemd.NewWaiter("beanstack-microvm-")
	if err != nil {
		panic(fmt.Errorf("failed to create systemd waiter: %w", err))
	}

	Instance = &manager{
		clock:                        clk,
		terminalServerAgentAPI:       config.TerminalServerAgentAPI,
		terminalServerExecutablePath: config.TerminalServerExecutablePath,
		instanceStorageDirectory:     config.InstanceStorageDirectory,
		instanceRuntimeDirectory:     config.InstanceRuntimeDirectory,
		cloudHypervisorPath:          config.CloudHypervisorPath,
		guestInitramfsPath:           config.GuestInitramfsPath,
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

	if d.GetStatus(ctx) != driver.Uninitialized {
		return fmt.Errorf("vm is already created")
	}

	err = os.MkdirAll(m.getStorageDirectory(opts.ID), 0o755)
	if err != nil {
		return fmt.Errorf("creating instance storage directory: %w", err)
	}

	err = d.Create(driver.CreateOptions{
		ImageSourcePath:   opts.Image,
		ImageSourceFormat: "raw",
	})
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.vms[opts.ID] = vmConfig{
		cpuCores:      opts.CPUCores,
		ramBytes:      opts.RAMBytes,
		diskBytes:     opts.DiskBytes,
		readonlyDisk:  opts.ReadonlyDisk,
		kernel:        opts.Kernel,
		initMode:      opts.InitMode,
		cloudInit:     opts.CloudInit,
		imageMetadata: opts.ImageMetadata,
		networks:      opts.Networks,
		serialNumber:  opts.SerialNumber,
	}

	return nil
}

func (m *manager) ModifyVM(ctx context.Context, opts ModifyVMOptions) error {
	if _, err := m.getDriver(ctx, opts.ID); err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.vms[opts.ID]
	if !ok {
		return fmt.Errorf("unknown VM %s", opts.ID)
	}

	m.vms[opts.ID] = vmConfig{
		cpuCores:      opts.CPUCores,
		ramBytes:      opts.RAMBytes,
		diskBytes:     opts.DiskBytes,
		readonlyDisk:  opts.ReadonlyDisk,
		kernel:        existing.kernel,
		initMode:      existing.initMode,
		cloudInit:     existing.cloudInit,
		imageMetadata: existing.imageMetadata,
		networks:      opts.Networks,
		serialNumber:  existing.serialNumber,
	}

	return nil
}

func (m *manager) bootPayload(initMode InitMode, serialNumber string) (string, string, error) {
	switch initMode {
	case InitModeBeanstack:
		cmdline := fmt.Sprintf("%s %s=%s", baseCmdline, SerialNumberCmdlineKey, serialNumber)
		return m.guestInitramfsPath, cmdline, nil

	case InitModeImage:
		return "", imageInitCmdline, nil

	default:
		return "", "", fmt.Errorf("unknown init mode: %s", initMode)
	}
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

	err = os.MkdirAll(m.getRuntimeDirectory(id), 0o755)
	if err != nil {
		return fmt.Errorf("creating instance runtime directory: %w", err)
	}

	initramfs, cmdline, err := m.bootPayload(cfg.initMode, cfg.serialNumber)
	if err != nil {
		return fmt.Errorf("resolving boot payload: %w", err)
	}

	err = d.Start(ctx, driver.StartOptions{
		CPUCount:     cfg.cpuCores,
		MemorySize:   cfg.ramBytes,
		DiskSize:     cfg.diskBytes,
		ReadonlyDisk: cfg.readonlyDisk,
		Kernel:       cfg.kernel,
		Initramfs:    initramfs,
		Cmdline:      cmdline,
		CloudInit: driver.CloudInit{
			Meta:    cfg.cloudInit.Meta,
			Vendor:  cfg.cloudInit.Vendor,
			User:    cfg.cloudInit.User,
			Network: cfg.cloudInit.Network,
		},
		ImageMetadata:   cfg.imageMetadata,
		Volumes:         toDriverVolumes(cfg.volumes),
		NetworkAdapters: toDriverNetworkAdapters(cfg.networks),
		OemStrings:      []string{cfg.serialNumber},
	})
	if err != nil {
		return fmt.Errorf("starting vm: %w", err)
	}

	m.eventHandler.HandleEvent(VMStartedEvent{
		InstanceID: id,
		Timestamp:  m.clock.Now(),
	})

	return nil
}

func (m *manager) StopVM(ctx context.Context, id uuid.UUID) error {
	d, err := m.getDriver(ctx, id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	err = d.Stop(ctx)
	if err != nil {
		return fmt.Errorf("stopping vm: %w", err)
	}

	m.eventHandler.HandleEvent(VMStoppedEvent{
		InstanceID: id,
		Timestamp:  m.clock.Now(),
	})

	return nil
}

func (m *manager) RestartVM(ctx context.Context, id uuid.UUID) error {
	m.mu.RLock()
	cfg, ok := m.vms[id]
	m.mu.RUnlock()

	if !ok {
		return fmt.Errorf("unknown VM %s", id)
	}

	err := m.StopVM(ctx, id)
	if err != nil {
		return fmt.Errorf("stopping vm: %w", err)
	}

	err = m.StartVM(ctx, id, cfg.volumes)
	if err != nil {
		return fmt.Errorf("starting vm: %w", err)
	}

	m.eventHandler.HandleEvent(VMRestartedEvent{
		InstanceID: id,
		Timestamp:  m.clock.Now(),
	})

	return nil
}

func (m *manager) DeleteVM(ctx context.Context, id uuid.UUID) error {
	d, err := m.getDriver(ctx, id)
	if err != nil {
		return fmt.Errorf("getting driver: %w", err)
	}

	status := d.GetStatus(ctx)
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

		states = append(states, VMStateInfo{ID: id, State: d.GetStatus(ctx)})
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

	d, err := driver.New(
		driver.WithClock(m.clock),
		driver.WithSystemID(instanceID),
		driver.WithStorageDirectory(m.getStorageDirectory(instanceID)),
		driver.WithRuntimeDirectory(m.getRuntimeDirectory(instanceID)),
		driver.WithCloudHypervisorPath(m.cloudHypervisorPath),
		driver.WithLogger(&logger{}),
		driver.WithSystemdStrategy(driver.SystemdStrategyOptions{
			UnitNamePrefix: "beanstack-microvm-",
			SELinuxContext: "system_u:system_r:svirt_t:s0",
		}, m.sdWaiter),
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

func toDriverVolumes(volumes []VolumeOptions) []driver.VolumeOptions {
	result := make([]driver.VolumeOptions, 0, len(volumes))
	for _, volume := range volumes {
		result = append(result, driver.VolumeOptions{
			Serial: volume.Serial,
			Path:   volume.Path,
		})
	}

	return result
}

func toDriverNetworkAdapters(networks []NetworkOptions) []driver.NetworkAdapter {
	adapters := make([]driver.NetworkAdapter, 0, len(networks))
	for _, network := range networks {
		adapters = append(adapters, driver.NewTapNetworkAdapter(network.AdapterName, network.MacAddress))
	}

	return adapters
}

type logger struct{}

func (l *logger) Logf(format string, v ...any) {
	logging.Logger.Infof(format, v...)
}
