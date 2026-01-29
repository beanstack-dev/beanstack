package manager

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/pointer"
	"beanstack/oci/download"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"time"

	"github.com/firecracker-microvm/firecracker-go-sdk"
	"github.com/firecracker-microvm/firecracker-go-sdk/client/models"
	"github.com/google/uuid"
)

type ReconcileMicroVmRequest struct {
	Id             uuid.UUID
	Kernel         string
	Image          string
	DiskBytes      uint64
	ReadonlyRootfs bool
}

func (m *manager) ScheduleMicroVm(request ReconcileMicroVmRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	activeReconciliation, hasActive := m.activeReconciliations[request.Id]
	if hasActive {
		// TODO: under certain circumstances (e.g. delete, maybe force stop, maybe even others), the active reconciliation should be cancelled and the new one started immediately
		_ = activeReconciliation

		m.queuedReconciliations[request.Id] = request
	} else {
		m.startReconciliation(request)
	}

	return nil
}

func (m *manager) startReconciliation(request ReconcileMicroVmRequest) {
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
			fmt.Printf("reonciliation failed: %v", err)
		}

		// check if there is another reconciliation queued for the same instance and run it
		m.mu.Lock()
		_, ok := m.queuedReconciliations[request.Id]
		m.mu.Unlock()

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

func (m *manager) runReconciliation(_ context.Context, request ReconcileMicroVmRequest) error {
	logging.Logger.Infof("Reconciling microvm: %v", request.Id)

	// check if microvm exists
	// TODO: implement microvm existence check
	exists := false

	if !exists {
		err := m.prepareMicroVmDirectory(request)
		if err != nil {
			return fmt.Errorf("preparing microvm directory: %w", err)
		}

		err = m.createMicroVm(request)
		if err != nil {
			return fmt.Errorf("creating microvm: %w", err)
		}
	}

	return nil
}

func (m *manager) prepareMicroVmDirectory(request ReconcileMicroVmRequest) error {
	instanceStoragePath := path.Join(m.microVmStorageDirectory, request.Id.String())

	err := os.RemoveAll(instanceStoragePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing existing microvm directory: %w", err)
	}
	err = os.MkdirAll(instanceStoragePath, 0755)
	if err != nil {
		return fmt.Errorf("creating microvm directory: %w", err)
	}

	kernelFileName := fmt.Sprintf("%x.kernel", sha256.Sum256([]byte(request.Kernel)))
	err = copyFile(path.Join(m.kernelStorageDirectory, kernelFileName), path.Join(instanceStoragePath, "kernel"))
	if err != nil {
		return fmt.Errorf("copying kernel file: %w", err)
	}

	imageRef, err := download.ParseImageRef(request.Image)
	if err != nil {
		return fmt.Errorf("parsing oci image ref: %w", err)
	}
	imageFileName := path.Join(m.convertedOciImageDirectory, imageRef.Hash(), "ext4.img")
	err = copyFile(imageFileName, path.Join(instanceStoragePath, "rootfs.ext4"))
	if err != nil {
		return fmt.Errorf("copying image file: %w", err)
	}

	sizeString := bytesToSizeString(request.DiskBytes)
	err = resizeRootFS(path.Join(instanceStoragePath, "rootfs.ext4"), sizeString)
	if err != nil {
		return fmt.Errorf("resizing rootfs: %w", err)
	}

	return nil
}

func bytesToSizeString(b uint64) string {
	const (
		KiB = 1024
		MiB = KiB * 1024
		GiB = MiB * 1024
		TiB = GiB * 1024
	)

	switch {
	case b%TiB == 0:
		return fmt.Sprintf("%dT", b/TiB)
	case b%GiB == 0:
		return fmt.Sprintf("%dG", b/GiB)
	case b%MiB == 0:
		return fmt.Sprintf("%dM", b/MiB)
	case b%KiB == 0:
		return fmt.Sprintf("%dK", b/KiB)
	default:
		return fmt.Sprintf("%d", b) // bytes
	}
}

func (m *manager) createMicroVm(request ReconcileMicroVmRequest) error {
	instanceStoragePath := path.Join(m.microVmStorageDirectory, request.Id.String())
	vcpu := int64(2)
	mem := int64(2048)

	err := os.RemoveAll(m.microVmStorageDirectory)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing existing microvm directory: %w", err)
	}

	err = os.MkdirAll(instanceStoragePath, 0755)
	if err != nil {
		return fmt.Errorf("creating jailer directory: %w", err)
	}

	err = os.MkdirAll(path.Join(instanceStoragePath, "jailer"), 0755)
	if err != nil {
		return fmt.Errorf("creating jailer directory: %w", err)
	}

	cfg := firecracker.Config{
		SocketPath:      "firecracker.sock",
		KernelImagePath: path.Join(instanceStoragePath, "kernel"),
		KernelArgs:      "console=ttyS0 reboot=k panic=1 pci=off root=/dev/vda init=/bin/sh",
		Drives: []models.Drive{
			{
				DriveID:      pointer.To("rootfs"),
				PathOnHost:   pointer.To(path.Join(instanceStoragePath, "rootfs.ext4")),
				IsRootDevice: pointer.To(true),
				IsReadOnly:   pointer.To(request.ReadonlyRootfs),
			},
		},
		MachineCfg: models.MachineConfiguration{
			VcpuCount:       &vcpu,
			MemSizeMib:      &mem,
			Smt:             pointer.To(false),
			TrackDirtyPages: false,
		},
		JailerCfg: &firecracker.JailerConfig{
			ID:             request.Id.String(),
			JailerBinary:   "/usr/local/bin/jailer",
			ChrootBaseDir:  path.Join(instanceStoragePath, "jailer"),
			UID:            pointer.To(1000),
			GID:            pointer.To(1000),
			NumaNode:       pointer.To(0),
			ChrootStrategy: firecracker.NewNaiveChrootStrategy(path.Join(instanceStoragePath, "kernel")),
			Daemonize:      true,
			Stdout:         os.Stdout,
			Stderr:         os.Stderr,
			Stdin:          os.Stdin,
			ExecFile:       "/usr/local/bin/firecracker",
			CgroupVersion:  "2",
		},
	}

	fmt.Printf("Starting microvm with config %+v\n", cfg)
	machine, err := firecracker.NewMachine(context.Background(), cfg)
	if err != nil {
		return fmt.Errorf("creating microvm machine: %w", err)
	}

	// This is a workaround for a bugfix. See: https://github.com/firecracker-microvm/firecracker-go-sdk/issues/704
	machine.Handlers.FcInit = machine.Handlers.FcInit.AppendAfter("fcinit.BootstrapLogging", firecracker.Handler{
		Name: "beanstack.WaitForSocket",
		Fn: func(ctx context.Context, machine *firecracker.Machine) error {
			deadline := time.Now().Add(time.Second * 5)
			for time.Now().Before(deadline) {
				_, err := os.Stat(path.Join(instanceStoragePath, "jailer", "firecracker", cfg.JailerCfg.ID, "root", "firecracker.sock"))
				if err == nil {
					return nil
				}
				time.Sleep(time.Millisecond * 100)
			}
			return fmt.Errorf("timed out waiting for socket")
		},
	})

	err = machine.Start(context.Background())
	if err != nil {
		return fmt.Errorf("starting microvm: %w", err)
	}

	return nil
}

func resizeRootFS(path string, size string) error {
	cmds := [][]string{
		{"truncate", "-s", size, path},
		{"resize2fs", path},
	}

	for _, cmd := range cmds {
		c := exec.Command(cmd[0], cmd[1:]...)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("running %s: %w", cmd[0], err)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
