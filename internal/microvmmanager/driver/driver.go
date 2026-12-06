package driver

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/files"
	"beanstack/internal/utils/pointer"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path"
	"sort"
	"sync"
	"time"

	"github.com/The127/go-clock"

	chclient "github.com/the127/go-cloud-hypervisor-client"

	"github.com/google/uuid"
	"github.com/gwenya/qemu-driver/execution"
)

type Driver interface {
	Create(opts CreateOptions) error
	Start(ctx context.Context, opts StartOptions) error
	Stop(ctx context.Context) error
	Reboot() error
	GetStatus(ctx context.Context) Status

	io.Closer
}

type (
	StorageFilename string
	RuntimeFilename string
)

const (
	rootDiskFileName      StorageFilename = "rootfs.raw"
	cloudInitSeedFileName StorageFilename = "cloud-init.img"
	createdFlagFileName   StorageFilename = "created"
	apiSocketFileName     RuntimeFilename = "api.sock"
	unitNameFileName      RuntimeFilename = "unit-name"

	ConsoleSocketFileName RuntimeFilename = "console.sock"
)

const (
	rootDiskBlockSize = 4096
	e2fsckErrorsFixed = 1
)

type driver struct {
	clock               clock.Service
	logger              Logger
	cloudHypervisorPath string
	systemID            uuid.UUID
	storageDirectory    string
	runtimeDirectory    string

	executionStrategy execution.Strategy

	mu sync.Mutex
}

func New(opts ...Option) (Driver, error) {
	d := &driver{}

	sort.Slice(opts, func(i, j int) bool {
		return opts[i].priority() < opts[j].priority()
	})

	for _, opt := range opts {
		err := opt.apply(d)
		if err != nil {
			return nil, err
		}
	}

	if d.clock == nil {
		return nil, errors.New("the driver needs a clock, pass WithClock")
	}

	if _, err := d.executionStrategy.FindRunning(); err != nil {
		return nil, err
	}

	return d, nil
}

func (d *driver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.executionStrategy.Close()
}

func (d *driver) storagePath(name StorageFilename) string {
	return path.Join(d.storageDirectory, string(name))
}

func (d *driver) runtimePath(name RuntimeFilename) string {
	return path.Join(d.runtimeDirectory, string(name))
}

func (d *driver) newClient() (*chclient.ClientWithResponses, error) {
	return newChClient(d.runtimePath(apiSocketFileName))
}

func (d *driver) Create(opts CreateOptions) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	isRunning, err := d.executionStrategy.IsRunning()
	if err != nil {
		return fmt.Errorf("checking if cloud-hypervisor is running: %w", err)
	}

	if isRunning {
		return fmt.Errorf("cloud-hypervisor process is running")
	}

	err = d.createRootDisk(opts.ImageSourcePath, opts.ImageSourceFormat)
	if err != nil {
		return fmt.Errorf("creating root disk: %w", err)
	}

	err = os.WriteFile(d.storagePath(createdFlagFileName), nil, 0o644)
	if err != nil {
		return fmt.Errorf("creating flag file: %w", err)
	}

	return nil
}

func (d *driver) createRootDisk(sourcePath string, sourceFormat string) error {
	rootDiskPath := d.storagePath(rootDiskFileName)

	err := os.RemoveAll(rootDiskPath)
	if err != nil {
		return fmt.Errorf("deleting existing root disk: %w", err)
	}

	args := []string{"convert"}
	if sourceFormat != "" {
		args = append(args, "-f", sourceFormat)
	}

	args = append(args, "-O", "raw", sourcePath, rootDiskPath)

	err = runCmd("qemu-img", args...)
	if err != nil {
		return fmt.Errorf("converting image: %w", err)
	}

	return nil
}

func (d *driver) resizeRootDisk(size uint64) error {
	rootDiskPath := d.storagePath(rootDiskFileName)

	alignedSize := size - (size % rootDiskBlockSize)

	stat, err := os.Stat(rootDiskPath)
	if err != nil {
		return fmt.Errorf("stat %q: %w", rootDiskPath, err)
	}

	if uint64(stat.Size()) == alignedSize { //nolint:gosec // File sizes are never negative.
		return nil
	}

	err = checkRootDiskFilesystem(rootDiskPath)
	if err != nil {
		return fmt.Errorf("checking root filesystem: %w", err)
	}

	err = runCmd("truncate", "-s", fmt.Sprintf("%d", alignedSize), rootDiskPath)
	if err != nil {
		return fmt.Errorf("truncating root disk: %w", err)
	}

	err = runCmd("resize2fs", rootDiskPath)
	if err != nil {
		return fmt.Errorf("resizing root filesystem: %w", err)
	}

	return nil
}

func checkRootDiskFilesystem(rootDiskPath string) error {
	cmd := exec.Command("e2fsck", "-p", "-f", rootDiskPath) //nolint:gosec // The path is the instance's root disk, and exec runs no shell.
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err == nil {
		return nil
	}

	var exitErr *exec.ExitError

	isExitError := errors.As(err, &exitErr)
	if isExitError && exitErr.ExitCode() == e2fsckErrorsFixed {
		return nil
	}

	return err
}

func (d *driver) Start(ctx context.Context, opts StartOptions) error {
	ctx = context.WithoutCancel(ctx)

	d.mu.Lock()
	defer d.mu.Unlock()

	status := d.getStatus(ctx)
	if status == Running || status == Paused {
		return fmt.Errorf("vm is already running")
	}

	if opts.DiskSize != 0 {
		err := d.resizeRootDisk(opts.DiskSize)
		if err != nil {
			return fmt.Errorf("resizing root disk: %w", err)
		}
	}

	err := os.RemoveAll(d.runtimePath(apiSocketFileName))
	if err != nil {
		return fmt.Errorf("removing old api socket: %w", err)
	}

	err = os.RemoveAll(d.runtimePath(ConsoleSocketFileName))
	if err != nil {
		return fmt.Errorf("removing old console socket: %w", err)
	}

	// cloud-hypervisor's --api-socket accepts fd=<fd> for a pre-bound listening socket, so we
	// bind it ourselves before exec instead of racing the child to create the path.
	apiSocketFile, err := d.makeUnixListener(ctx, d.runtimePath(apiSocketFileName))
	if err != nil {
		return fmt.Errorf("creating api socket: %w", err)
	}

	cmd := []string{d.cloudHypervisorPath, "--api-socket", "fd=3"}

	_, err = d.executionStrategy.Start(cmd, []*os.File{apiSocketFile})

	closeErr := apiSocketFile.Close()
	if closeErr != nil {
		d.logger.Logf("closing parent's copy of the api socket fd: %v", closeErr)
	}

	if err != nil {
		return fmt.Errorf("starting cloud-hypervisor: %w", err)
	}

	client, err := d.newClient()
	if err != nil {
		_ = d.executionStrategy.Kill()
		return fmt.Errorf("creating api client: %w", err)
	}

	cpuCount := opts.CPUCount
	if cpuCount == 0 {
		cpuCount = 1
	}

	rootDiskPath := d.storagePath(rootDiskFileName)
	consoleSocketPath := d.runtimePath(ConsoleSocketFileName)

	disks := []chclient.DiskConfig{{
		Path:      &rootDiskPath,
		Readonly:  &opts.ReadonlyDisk,
		ImageType: pointer.To(chclient.ImageType("Raw")),
	}}

	if !opts.CloudInit.isEmpty() || opts.ImageMetadata != "" {
		seedPath := d.storagePath(cloudInitSeedFileName)

		err := opts.CloudInit.writeSeed(seedPath, opts.ImageMetadata)
		if err != nil {
			return fmt.Errorf("writing cloud-init seed: %w", err)
		}

		disks = append(disks, chclient.DiskConfig{
			Path:      &seedPath,
			Readonly:  pointer.To(true),
			ImageType: pointer.To(chclient.ImageType("Raw")),
		})
	}

	for _, volume := range opts.Volumes {
		disks = append(disks, chclient.DiskConfig{
			Path:      pointer.To(volume.Path),
			Serial:    pointer.To(volume.Serial),
			Readonly:  pointer.To(false),
			ImageType: pointer.To(chclient.ImageType("Raw")),
		})
	}

	payload := chclient.PayloadConfig{
		Kernel:  &opts.Kernel,
		Cmdline: &opts.Cmdline,
	}
	if opts.Initramfs != "" {
		payload.Initramfs = &opts.Initramfs
	}

	cfg := chclient.VmConfig{
		Cpus: &chclient.CpusConfig{
			BootVcpus: int(cpuCount),
			MaxVcpus:  int(cpuCount),
		},
		Memory: &chclient.MemoryConfig{
			Size: int64(opts.MemorySize), //nolint:gosec // Memory sizes stay below 2^63 bytes.
		},
		Payload: payload,
		Disks:   &disks,
		Serial: &chclient.SerialConfig{
			Mode:   "Socket",
			Socket: &consoleSocketPath,
		},
		Console: &chclient.ConsoleConfig{
			Mode: "Off",
		},
	}

	if len(opts.OemStrings) > 0 {
		cfg.Platform = &chclient.PlatformConfig{
			OemStrings: &opts.OemStrings,
		}
	}

	createCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	createResp, err := client.CreateVMWithResponse(createCtx, cfg)
	if err != nil {
		_ = d.executionStrategy.Kill()
		return fmt.Errorf("creating vm via api: %w", err)
	}

	err = checkResponseStatus(createResp.StatusCode(), createResp.Body)
	if err != nil {
		_ = d.executionStrategy.Kill()
		return err
	}

	err = os.Chmod(consoleSocketPath, 0o777) //nolint:gosec // The terminal server runs as a DynamicUser and attaches to the console.
	if err != nil {
		_ = d.executionStrategy.Kill()
		return fmt.Errorf("changing permissions on console socket: %w", err)
	}

	for _, adapter := range opts.NetworkAdapters {
		tapFd, err := openMacvtapFd(adapter.name)
		if err != nil {
			_ = d.executionStrategy.Kill()
			return fmt.Errorf("opening tap for network adapter %q: %w", adapter.name, err)
		}

		err = d.addNetDevice(ctx, adapter.macAddress.String(), tapFd)
		closeErr := tapFd.Close()

		if err != nil {
			_ = d.executionStrategy.Kill()
			return fmt.Errorf("adding network adapter %q: %w", adapter.name, err)
		}

		if closeErr != nil {
			d.logger.Logf("closing parent's copy of the tap fd for %q: %v", adapter.name, closeErr)
		}
	}

	bootResp, err := client.BootVMWithResponse(createCtx)
	if err != nil {
		_ = d.executionStrategy.Kill()
		return fmt.Errorf("booting vm via api: %w", err)
	}

	err = checkResponseStatus(bootResp.StatusCode(), bootResp.Body)
	if err != nil {
		_ = d.executionStrategy.Kill()
		return err
	}

	return nil
}

func (d *driver) makeUnixListener(ctx context.Context, socketPath string) (*os.File, error) {
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("creating listener: %w", err)
	}
	defer logging.CloseAndLog(ctx, listener, "console listener")

	listener.SetUnlinkOnClose(false)

	err = os.Chmod(socketPath, 0o777) //nolint:gosec // The terminal server runs as a DynamicUser and attaches to the console.
	if err != nil {
		return nil, fmt.Errorf("changing permissions on socket path: %w", err)
	}

	socketFile, err := listener.File()
	if err != nil {
		return nil, fmt.Errorf("getting fd from listener: %w", err)
	}

	return socketFile, nil
}

func (d *driver) Stop(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)

	d.mu.Lock()
	defer d.mu.Unlock()

	status := d.getStatus(ctx)
	if status == Stopped || status == Uninitialized {
		return nil
	}

	if status != Running && status != Paused {
		return fmt.Errorf("cannot stop vm in state %s", status)
	}

	client, err := d.newClient()
	if err != nil {
		return fmt.Errorf("creating api client: %w", err)
	}

	powerCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	powerButtonResp, err := client.PowerButtonVMWithResponse(powerCtx)
	if err == nil {
		err = checkResponseStatus(powerButtonResp.StatusCode(), powerButtonResp.Body)
	}

	if err != nil {
		d.logger.Logf("graceful shutdown request failed, killing instead: %v", err)
	} else {
		d.waitForShutdown(ctx, 15*time.Second)
	}

	// A fresh cloud-hypervisor process is always spawned on the next Start(), so we always
	// kill the process here rather than keeping it (and its VM config) alive across cycles.
	err = d.executionStrategy.Kill()
	if err != nil {
		return fmt.Errorf("stopping cloud-hypervisor process: %w", err)
	}

	return nil
}

func (d *driver) waitForShutdown(ctx context.Context, timeout time.Duration) {
	client, err := d.newClient()
	if err != nil {
		return
	}

	deadline := d.clock.Now().Add(timeout)
	for d.clock.Now().Before(deadline) {
		infoCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		resp, err := client.GetVmInfoWithResponse(infoCtx)

		cancel()

		if err == nil && resp.JSON200 != nil && mapVMState(string(resp.JSON200.State)) == Stopped {
			return
		}

		time.Sleep(250 * time.Millisecond)
	}
}

func (d *driver) Reboot() error {
	// unused: manager.RestartVM does Stop()+Start() itself, same as qemumanager's RestartVM
	// does rather than calling qemu-driver's (also unimplemented) Driver.Reboot().
	panic("implement me")
}

func (d *driver) getStatus(ctx context.Context) Status {
	isRunning, err := d.executionStrategy.IsRunning()
	if err != nil {
		d.logger.Logf("checking if cloud-hypervisor is running failed: %v", err)
		return Unknown
	}

	if !isRunning {
		isCreated, err := files.Exists(d.storagePath(createdFlagFileName))
		if err != nil {
			d.logger.Logf("checking creation flag existence failed: %v", err)
			return Unknown
		}

		if !isCreated {
			return Uninitialized
		}

		return Stopped
	}

	client, err := d.newClient()
	if err != nil {
		d.logger.Logf("creating api client failed: %v", err)
		return Unknown
	}

	infoCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	resp, err := client.GetVmInfoWithResponse(infoCtx)
	if err != nil {
		d.logger.Logf("querying vm info failed: %v", err)
		return Unknown
	}

	err = checkResponseStatus(resp.StatusCode(), resp.Body)
	if err != nil {
		d.logger.Logf("querying vm info failed: %v", err)
		return Unknown
	}

	if resp.JSON200 == nil {
		return Unknown
	}

	return mapVMState(string(resp.JSON200.State))
}

func (d *driver) GetStatus(ctx context.Context) Status {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.getStatus(ctx)
}

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...) //nolint:gosec // Callers pass constant tools and beanstack-built paths, and exec runs no shell.
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
