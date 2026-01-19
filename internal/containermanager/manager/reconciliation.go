package manager

import (
	"beanstack/internal/shared/types"
	"beanstack/oci"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/opencontainers/runtime-spec/specs-go"
	"go.podman.io/storage"
	"golang.org/x/sys/unix"
)

type ReconcileContainerRequest struct {
	Id    uuid.UUID
	Image string
	State types.ContainerState
}

func (m *manager) ScheduleContainer(request ReconcileContainerRequest) error {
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

func (m *manager) startReconciliation(request ReconcileContainerRequest) {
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

func (m *manager) runReconciliation(ctx context.Context, request ReconcileContainerRequest) error {
	// check if container exists
	runtime := oci.NewRuncRuntime(m.ociRuntimeExecutable)
	containerId := request.Id.String()

	_, err := runtime.State(containerId)
	exists := err == nil // we assume it does not exist if our call to state fails

	if !exists {
		if request.State == types.ContainerStateDeleted {
			return nil
		}

		mountPoint, _, err := createRootFs(m.ociStore, containerId, request.Image)
		if err != nil {
			return fmt.Errorf("creating rootfs: %w", err)
		}

		err = createBundle(m.ociRuntimeStorageDirectory, containerId, mountPoint)
		if err != nil {
			return fmt.Errorf("creating bundle: %w", err)
		}

		err = runtime.Create(containerId, request.Image)
		if err != nil {
			return fmt.Errorf("creating container: %w", err)
		}
	}

	switch request.State {
	case types.ContainerStateRunning:
		err := m.ensureContainerRunning(runtime, request)
		if err != nil {
			return err
		}

	case types.ContainerStateStopped:
		err := m.ensureContainerStopped(runtime, request)
		if err != nil {
			return err
		}

	case types.ContainerStateDeleted:
		err := m.ensureContainerDeleted(runtime, request)
		if err != nil {
			return err
		}

	default:
		return fmt.Errorf("unsupported state: %s", request.State)
	}

	return nil
}

func (m *manager) ensureContainerRunning(runtime oci.Runtime, request ReconcileContainerRequest) error {
	containerId := request.Id.String()
	state, err := runtime.State(containerId)
	if err != nil {
		return fmt.Errorf("getting container state: %w", err)
	}

	switch state.Status {
	case specs.StateRunning:
		return nil

	case specs.StateCreated, specs.StateStopped:
		err := runtime.Start(containerId, true)
		if err != nil {
			return fmt.Errorf("starting container: %w", err)
		}
		return nil

	default:
		return fmt.Errorf("unsupported container state: %s", state.Status)
	}
}

func (m *manager) ensureContainerStopped(runtime oci.Runtime, request ReconcileContainerRequest) error {
	containerId := request.Id.String()
	state, err := runtime.State(containerId)
	if err != nil {
		return fmt.Errorf("getting container state: %w", err)
	}

	switch state.Status {
	case specs.StateStopped, specs.StateCreated:
		return nil

	case specs.StateRunning:
		err := runtime.Kill(containerId, unix.SIGKILL)
		if err != nil {
			return fmt.Errorf("starting container: %w", err)
		}
		return nil

	default:
		return fmt.Errorf("unsupported container state: %s", state.Status)
	}
}

func (m *manager) ensureContainerDeleted(runtime oci.Runtime, request ReconcileContainerRequest) error {
	err := m.ensureContainerStopped(runtime, request)
	if err != nil {
		return fmt.Errorf("stopping container: %w", err)
	}

	containerId := request.Id.String()
	err = runtime.Delete(containerId)
	if err != nil {
		return fmt.Errorf("deleting container: %w", err)
	}

	return nil
}

func createRootFs(store storage.Store, containerID, imageName string) (string, string, error) {
	img, err := store.Image(imageName)
	if err != nil {
		return "", "", err
	}

	layer, err := store.CreateLayer(
		containerID,
		img.TopLayer,
		nil,
		"",
		false,
		nil,
	)
	if err != nil {
		return "", "", fmt.Errorf("creating editable layer: %w", err)
	}

	mountPoint, err := store.Mount(layer.ID, "")
	if err != nil {
		return "", "", fmt.Errorf("creating mount point: %w", err)
	}

	// we don't do anything with the layerid yet, but we need to unmount it if we delete the container and delete it via the store
	return mountPoint, layer.ID, nil
}

func createBundle(storagePath, containerId, rootfs string) error {
	bundlePath := path.Join(storagePath, containerId)
	if err := os.MkdirAll(bundlePath, 0755); err != nil {
		return err
	}

	spec := &specs.Spec{
		Version: specs.Version,

		Root: &specs.Root{
			Path:     rootfs, // ← storage mount
			Readonly: false,
		},

		Process: &specs.Process{
			Args: []string{"sleep", "infinity"},
			Cwd:  "/",
			Env: []string{
				"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			},
		},

		Linux: &specs.Linux{
			Namespaces: []specs.LinuxNamespace{
				{Type: specs.PIDNamespace},
				{Type: specs.MountNamespace},
				{Type: specs.NetworkNamespace},
				{Type: specs.UTSNamespace},
				{Type: specs.IPCNamespace},
			},
		},

		Mounts: []specs.Mount{
			{Destination: "/proc", Type: "proc", Source: "proc"},
			{Destination: "/sys", Type: "sysfs", Source: "sysfs", Options: []string{"ro"}},
		},
	}

	f, err := os.Create(filepath.Join(bundlePath, "config.json"))
	if err != nil {
		return err
	}
	defer f.Close()

	return json.NewEncoder(f).Encode(spec)
}
