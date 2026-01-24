package manager

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"beanstack/oci/runtime"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"

	"github.com/google/uuid"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"
	imageStorage "go.podman.io/image/v5/storage"
	"go.podman.io/storage"
	"golang.org/x/sys/unix"
)

type ReconcileContainerRequest struct {
	Id             uuid.UUID
	Image          string
	ReadonlyRootFs bool
	State          types.ContainerState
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
	logging.Logger.Infof("Reconciling container: %v", request.Id)

	// check if container exists
	runtime := runtime.NewRuncRuntime(m.ociRuntimeExecutable)
	containerId := request.Id.String()

	_, err := runtime.State(containerId)
	exists := err == nil // we assume it does not exist if our call to state fails

	logging.Logger.Infof("Container exists: %v", exists)

	if !exists {
		logging.Logger.Infof("Container does not exist, creating it: %v", request.Id)
		if request.State == types.ContainerStateDeleted {
			err := m.sdNotifier.Notify("FDSTOREREMOVE=1", fmt.Sprintf("FDNAME=pty-%s", containerId))
			if err != nil {
				return fmt.Errorf("notifying systemd: %w", err)
			}

			err = runtime.Delete(containerId)
			if err != nil {
				return fmt.Errorf("deleting container: %w", err)
			}

			return nil
		}

		logging.Logger.Infof("storage directory: %s", m.ociRuntimeStorageDirectory)
		mountPoint, _, cfg, err := m.createRootFs(containerId, request.Image, request.ReadonlyRootFs)
		if err != nil {
			return fmt.Errorf("creating rootfs: %w", err)
		}

		logging.Logger.Infof("Creating bundle for container: %v", request.Id)
		err = m.createBundle(containerId, mountPoint, cfg)
		if err != nil {
			return fmt.Errorf("creating bundle: %w", err)
		}

		/*
			logging.Logger.Infof("Creating tty listener for container: %v", request.Id)
			socketPath := filepath.Join("/tmp", fmt.Sprintf("beanstack-%s-receive-tty.sock", containerId))
			_ = os.Remove(socketPath)
			ttyListener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
			if err != nil {
				return fmt.Errorf("creating tty listener: %w", err)
			}
			defer ttyListener.Close()

			logging.Logger.Infof("Setting deadline for tty listener: %v", request.Id)
			err = ttyListener.SetDeadline(time.Now().Add(5 * time.Second))
			if err != nil {
				return fmt.Errorf("setting tty listener deadline: %w", err)
			}

			logging.Logger.Infof("Starting go routine for tty connection: %v", request.Id)
			receiveChannel := make(chan *os.File)
			go func() {
				logging.Logger.Infof("Waiting for tty connection: %v", request.Id)
				conn, err := ttyListener.Accept()
				if err != nil {
					logging.Logger.Errorf("failed accepting tty connection: %v", err)
					return
				}
				defer conn.Close()

				fd, err := recvFD(conn.(*net.UnixConn))
				if err != nil {
					logging.Logger.Errorf("failed receiving tty fd: %v", err)
					return
				}

				logging.Logger.Infof("Received tty fd: %v", request.Id)
				receiveChannel <- fd
			}()
		*/

		logging.Logger.Infof("Creating container: %v", request.Id)
		err = runtime.Create(containerId, path.Join(m.ociRuntimeStorageDirectory, containerId), nil)
		if err != nil {
			return fmt.Errorf("creating container: %w", err)
		}

		logging.Logger.Infof("Container created: %v", request.Id)

		/*logging.Logger.Infof("Waiting for tty fd: %v", request.Id)
		select {
		case <-ctx.Done():
			logging.Logger.Infof("Context cancelled: %v", request.Id)
			return ctx.Err()

		case fd := <-receiveChannel:
			err = StoreFdInSystemd(fmt.Sprintf("pty-%s", containerId), int(fd.Fd()))
			if err != nil {
				return fmt.Errorf("storing tty fd in systemd: %w", err)
			}
		}
		*/
	}

	logging.Logger.Infof("Reconciling: %v", request.Id)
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

	logging.Logger.Infof("Reconciled: %v", request.Id)
	return nil
}

func recvFD(conn *net.UnixConn) (*os.File, error) {
	buf := make([]byte, 1)                 // normal data
	oob := make([]byte, unix.CmsgSpace(4)) // space for 1 FD

	n, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
	if err != nil {
		return nil, err
	}
	if n == 0 || oobn == 0 {
		return nil, fmt.Errorf("no FD received")
	}

	cms, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, err
	}

	for _, cm := range cms {
		fds, err := unix.ParseUnixRights(&cm)
		if err != nil {
			continue
		}
		if len(fds) > 0 {
			return os.NewFile(uintptr(fds[0]), "pty-master"), nil
		}
	}
	return nil, fmt.Errorf("no FD found in control messages")
}

func StoreFdInSystemd(name string, fd int) error {
	if len(name) > 255 {
		return fmt.Errorf("fd name too long")
	}

	socketAddr := &net.UnixAddr{
		Name: os.Getenv("NOTIFY_SOCKET"),
		Net:  "unixgram",
	}

	conn, err := net.DialUnix(socketAddr.Net, nil, socketAddr)
	// Error connecting to NOTIFY_SOCKET
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, _, err = conn.WriteMsgUnix([]byte(fmt.Sprintf("FDSTORE=1\nFDNAME=%s", name)), unix.UnixRights(fd), nil); err != nil {
		return err
	}

	return nil
}

func (m *manager) ensureContainerRunning(runtime runtime.Runtime, request ReconcileContainerRequest) error {
	containerId := request.Id.String()
	state, err := runtime.State(containerId)
	if err != nil {
		return fmt.Errorf("getting container state: %w", err)
	}

	logging.Logger.Infof("Container state: %+v", state)

	switch state.Status {
	case specs.StateRunning:
		logging.Logger.Infof("Container already running: %v", request.Id)
		return nil

	case specs.StateCreated, specs.StateStopped:
		logging.Logger.Infof("Starting container: %v", request.Id)
		err := runtime.Start(containerId, true)
		if err != nil {
			return fmt.Errorf("starting container: %w", err)
		}

		return nil

	default:
		return fmt.Errorf("unsupported container state: %s", state.Status)
	}
}

func (m *manager) ensureContainerStopped(runtime runtime.Runtime, request ReconcileContainerRequest) error {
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

func (m *manager) ensureContainerDeleted(runtime runtime.Runtime, request ReconcileContainerRequest) error {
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

func (m *manager) createRootFs(containerID, imageName string, editable bool) (string, string, v1.ImageConfig, error) {
	store, err := storage.GetStore(m.storeOpts)
	if err != nil {
		logging.Logger.Panicf("opening oci storage: %v", err)
	}
	defer func() {
		_, shutdownErr := store.Shutdown(false)
		if shutdownErr != nil {
			logging.Logger.Panicf("shutdown oci storage: %v", shutdownErr)
		}
	}()

	logging.Logger.Infof("Creating rootfs for container: %v, image: %s", containerID, imageName)
	img, err := store.Image(imageName)
	if err != nil {
		return "", "", v1.ImageConfig{}, fmt.Errorf("getting image %s from store: %w", imageName, err)
	}

	logging.Logger.Infof("Creating editable layer for container: %v", containerID)
	layer, err := store.CreateLayer(
		containerID,
		img.TopLayer,
		nil,
		"",
		editable,
		nil,
	)
	if err != nil {
		return "", "", v1.ImageConfig{}, fmt.Errorf("creating editable layer: %w", err)
	}

	logging.Logger.Infof("Mounting layer for container: %v", containerID)
	mountPoint, err := store.Mount(layer.ID, "")
	if err != nil {
		return "", "", v1.ImageConfig{}, fmt.Errorf("creating mount point: %w", err)
	}

	logging.Logger.Infof("Created rootfs for container: %v, image: %s", containerID, imageName)
	// we don't do anything with the layerid yet, but we need to unmount it if we delete the container and delete it via the store

	imageRef, err := imageStorage.Transport.ParseStoreReference(store, imageName)
	if err != nil {
		panic(fmt.Errorf("parsing storage reference: %w", err))
	}

	i, err := imageRef.NewImage(context.TODO(), nil)
	if err != nil {
		return "", "", v1.ImageConfig{}, fmt.Errorf("opening image: %w", err)
	}

	cfg, err := i.OCIConfig(context.TODO())
	if err != nil {
		return "", "", v1.ImageConfig{}, fmt.Errorf("reading image config: %w", err)
	}

	err = i.Close()
	if err != nil {
		return "", "", v1.ImageConfig{}, fmt.Errorf("closing image: %w", err)
	}

	return mountPoint, layer.ID, cfg.Config, nil
}

func (m *manager) createBundle(containerId string, rootfs string, cfg v1.ImageConfig) error {
	fmt.Printf("cfg: %+v\n", cfg)

	bundlePath := path.Join(m.ociRuntimeStorageDirectory, containerId)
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
			Args: cfg.Entrypoint,
			Cwd:  cfg.WorkingDir,
			Env:  cfg.Env,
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
