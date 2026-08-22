package manager

import (
	rpcTypes "beanstack/api/types"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"beanstack/oci/archive"
	"beanstack/oci/runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"
)

type ReconcileContainerRequest struct {
	Id             uuid.UUID
	Image          string
	ReadonlyRootFs bool
	State          types.ContainerState
	Hostname       string
	User           *rpcTypes.ContainerUser
	Process        *rpcTypes.ContainerProcess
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
			logging.FromContext(ctx).Errorf("reonciliation failed: %v", err)
		}

		// check if there is another reconciliation queued for the same instance and run it
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.activeReconciliations, request.Id)

		_, ok := m.queuedReconciliations[request.Id]

		if !ok {
			return
		}

		scheduled, ok := m.queuedReconciliations[request.Id]
		if !ok {
			return
		}

		delete(m.queuedReconciliations, request.Id)
		m.startReconciliation(scheduled)
	}()
}

func (m *manager) runReconciliation(ctx context.Context, request ReconcileContainerRequest) error {
	logging.FromContext(ctx).Infof("Reconciling container: %v", request.Id)

	// check if container exists
	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable)
	containerId := request.Id.String()

	_, err := ociRuntime.State(containerId)
	exists := err == nil // we assume it does not exist if our call to state fails

	logging.FromContext(ctx).Infof("Container exists: %v", exists)

	if !exists {
		/*logging.Logger.Infof("Container does not exist, creating it: %v", request.Id)
		if request.State == types.ContainerStateDeleted {
			err := m.sdNotifier.Notify("FDSTOREREMOVE=1", fmt.Sprintf("FDNAME=pty-%s", containerId))
			if err != nil {
				return fmt.Errorf("notifying systemd: %w", err)
			}

			err = ociRuntime.Delete(containerId)
			if err != nil {
				return fmt.Errorf("deleting container: %w", err)
			}

			return nil
		}*/

		err := m.prepareContainerDirectory(request)
		if err != nil {
			return fmt.Errorf("preparing container directory: %w", err)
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

		err = m.createContainer(ociRuntime, request)
		if err != nil {
			return fmt.Errorf("creating container: %w", err)
		}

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

	logging.FromContext(ctx).Infof("Reconciling: %v", request.Id)
	switch request.State {
	case types.ContainerStateRunning:
		err := m.ensureContainerRunning(ociRuntime, request)
		if err != nil {
			return err
		}

	case types.ContainerStateStopped:
		err := m.ensureContainerStopped(ociRuntime, request)
		if err != nil {
			return err
		}

	case types.ContainerStateDeleted:
		err := m.ensureContainerDeleted(ociRuntime, request)
		if err != nil {
			return err
		}

	default:
		return fmt.Errorf("unsupported state: %s", request.State)
	}

	logging.FromContext(ctx).Infof("Reconciled: %v", request.Id)
	return nil
}

func (m *manager) createContainer(crun runtime.Runtime, request ReconcileContainerRequest) error {
	name := request.Id.String()

	_ = unix.Unmount(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), 0)

	var manifest v1.Manifest
	manifestFile, err := os.Open(path.Join(m.ociContainerStorageDirectory, name, "manifest.json"))
	if err != nil {
		return fmt.Errorf("opening manifest file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer manifestFile.Close()

	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		return fmt.Errorf("decoding manifest file: %w", err)
	}

	var config v1.Image
	configFile, err := os.Open(path.Join(m.ociContainerStorageDirectory, name, "config.json"))
	if err != nil {
		return fmt.Errorf("opening config file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer configFile.Close()

	err = json.NewDecoder(configFile).Decode(&config)
	if err != nil {
		return fmt.Errorf("decoding config file: %w", err)
	}

	err = os.RemoveAll(path.Join(m.ociRuntimeStorageDirectory, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing existing container runtime directory: %w", err)
	}
	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name), 0755)
	if err != nil {
		return fmt.Errorf("creating container runtime directory: %w", err)
	}

	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs"), 0755)
	if err != nil {
		return fmt.Errorf("creating container rootfs directory: %w", err)
	}
	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "work"), 0755)
	if err != nil {
		return fmt.Errorf("creating container work directory: %w", err)
	}
	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "upper"), 0755)
	if err != nil {
		return fmt.Errorf("creating container upper directory: %w", err)
	}
	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), 0755)
	if err != nil {
		return fmt.Errorf("creating container merged directory: %w", err)
	}

	var lowerDirs []string
	for _, layer := range manifest.Layers {
		lowerDirs = append(lowerDirs, path.Join(m.ociContainerStorageDirectory, name, "layers", layer.Digest.Hex()))
	}
	slices.Reverse(lowerDirs)

	opts := fmt.Sprintf(
		"lowerdir=%s,upperdir=%s,workdir=%s",
		strings.Join(lowerDirs, ":"),
		path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "upper"),
		path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "work"),
	)

	err = unix.Mount("overlay", path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), "overlay", 0, opts)
	if err != nil {
		return fmt.Errorf("mounting overlay: %w", err)
	}

	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "bundle"), 0755)
	if err != nil {
		return fmt.Errorf("creating container bundle directory: %w", err)
	}

	err = unix.Symlink(
		path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"),
		path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "rootfs"),
	)
	if err != nil {
		return fmt.Errorf("creating container rootfs symlink: %w", err)
	}

	var args []string

	for _, entrypoint := range config.Config.Entrypoint {
		args = append(args, entrypoint)
	}

	for _, cmd := range config.Config.Cmd {
		args = append(args, cmd)
	}

	if len(args) == 0 {
		return fmt.Errorf("no entrypoint or cmd specified in container config")
	}

	cwd := config.Config.WorkingDir
	if cwd == "" {
		cwd = "/"
	}

	spec := &specs.Spec{
		Version:  specs.Version,
		Hostname: name,

		Root: &specs.Root{
			Path:     path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "rootfs"),
			Readonly: false,
		},

		Process: &specs.Process{
			Args: args,
			Cwd:  cwd,
			Env:  config.Config.Env,
			Capabilities: &specs.LinuxCapabilities{
				Bounding:  []string{"CAP_CHOWN", "CAP_DAC_OVERRIDE", "CAP_FOWNER", "CAP_FSETID", "CAP_KILL", "CAP_NET_BIND_SERVICE", "CAP_SETFCAP", "CAP_SETGID", "CAP_SETPCAP", "CAP_SETUID", "CAP_SYS_CHROOT"},
				Effective: []string{"CAP_CHOWN", "CAP_DAC_OVERRIDE", "CAP_FOWNER", "CAP_FSETID", "CAP_KILL", "CAP_NET_BIND_SERVICE", "CAP_SETFCAP", "CAP_SETGID", "CAP_SETPCAP", "CAP_SETUID", "CAP_SYS_CHROOT"},
				Permitted: []string{"CAP_CHOWN", "CAP_DAC_OVERRIDE", "CAP_FOWNER", "CAP_FSETID", "CAP_KILL", "CAP_NET_BIND_SERVICE", "CAP_SETFCAP", "CAP_SETGID", "CAP_SETPCAP", "CAP_SETUID", "CAP_SYS_CHROOT"},
			},
		},

		Linux: &specs.Linux{
			Namespaces: []specs.LinuxNamespace{
				{Type: specs.PIDNamespace},
				{Type: specs.MountNamespace},
				{Type: specs.NetworkNamespace},
				{Type: specs.UTSNamespace},
				{Type: specs.IPCNamespace},
				{Type: specs.TimeNamespace},
			},

			UIDMappings: []specs.LinuxIDMapping{
				{ContainerID: 0, HostID: 100000, Size: 65536},
			},
			GIDMappings: []specs.LinuxIDMapping{
				{ContainerID: 0, HostID: 100000, Size: 65536},
			},
		},

		Mounts: []specs.Mount{
			{Destination: "/proc", Type: "proc", Source: "proc"},
			{Destination: "/sys", Type: "sysfs", Source: "sysfs", Options: []string{"ro"}},
			{Destination: "/dev/pts", Type: "devpts", Source: "devpts", Options: []string{"newinstance", "ptmxmode=0666", "mode=0620"}},
		},
	}

	m.applyBundleOverrides(spec, request)

	bundleFile, err := os.Create(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "config.json"))
	if err != nil {
		return fmt.Errorf("creating container config file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer bundleFile.Close()

	err = json.NewEncoder(bundleFile).Encode(spec)
	if err != nil {
		return fmt.Errorf("encoding container spec: %w", err)
	}

	var ioOptions runtime.IoOption
	var recCh runtime.PtyReceiver
	var errCh chan error
	if spec.Process.Terminal {
		ioOptions, recCh, errCh = runtime.PtyIo()
	} else {
		_ = os.Remove(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "log.txt"))

		fmt.Println("Creating container log file...")
		logFile, err := os.Create(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "log.txt"))
		if err != nil {
			return fmt.Errorf("creating container log file: %w", err)
		}

		ioOptions = runtime.PipeIo(nil, logFile, logFile)
	}

	_ = crun.Delete(name, true)

	fmt.Println("Creating container...")
	err = crun.Create(name, path.Join(m.ociRuntimeStorageDirectory, name, "bundle"), &runtime.CreateOpts{
		IoOptions: ioOptions,
	})
	if err != nil {
		return fmt.Errorf("creating container with crun: %w", err)
	}

	var ptmx *os.File
	if spec.Process.Terminal {
		logging.Logger.Infof("Waiting for pty fd: %v", request.Id)
		select {
		case err = <-errCh:
			if err != nil {
				return fmt.Errorf("pty io error: %w", err)
			}

		case recFile := <-recCh:
			logging.Logger.Infof("Received pty fd: %v", request.Id)
			/*err = StoreFdInSystemd(fmt.Sprintf("pty-%s", name), int(ptmx.Fd()))
			if err != nil {
				return fmt.Errorf("storing pty fd in systemd: %w", err)
			}*/
			ptmx = recFile

		case <-time.Tick(time.Second * 10):
			return fmt.Errorf(
				"pty io timeout: container did not send a pty fd within 10 seconds",
			)
		}
	}

	logging.Logger.Infof("Adding container to manager: %v", request.Id)
	container := knownContainer{
		id: request.Id,
	}

	if ptmx != nil {
		container.ptmx = newDrainer(ptmx)
	}

	m.knownContainers[request.Id] = container

	logging.Logger.Infof("Starting container: %v", request.Id)
	err = crun.Start(name)
	if err != nil {
		return fmt.Errorf("starting container with crun: %w", err)
	}

	return nil
}

func (m *manager) applyBundleOverrides(spec *specs.Spec, request ReconcileContainerRequest) {
	if request.Hostname != "" {
		spec.Hostname = request.Hostname
	}

	if request.User != nil {
		spec.Process.User.UID = request.User.Uid
		spec.Process.User.GID = request.User.Gid
	}

	if request.Process != nil {
		if len(request.Process.Args) > 0 {
			spec.Process.Args = request.Process.Args
		}

		if request.Process.Cwd != "" {
			spec.Process.Cwd = request.Process.Cwd
		}

		if len(request.Process.Env) > 0 {
			var envStrings []string
			for k, v := range request.Process.Env {
				envStrings = append(envStrings, k+"="+v)
			}
			spec.Process.Env = envStrings
		}

		if request.Process.Terminal != nil {
			spec.Process.Terminal = request.Process.Terminal.Value
		}

		if request.Process.NoNewPrivileges != nil {
			spec.Process.NoNewPrivileges = request.Process.NoNewPrivileges.Value
		}
	}
}

func (m *manager) prepareContainerDirectory(request ReconcileContainerRequest) error {
	containerPath := path.Join(m.ociContainerStorageDirectory, request.Id.String())

	err := os.RemoveAll(containerPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing existing container directory: %w", err)
	}
	err = os.MkdirAll(containerPath, 0755)
	if err != nil {
		return fmt.Errorf("creating container directory: %w", err)
	}

	err = os.CopyFS(containerPath, os.DirFS(request.Image))
	if err != nil {
		return fmt.Errorf("copying image to container directory: %w", err)
	}

	manifestFile, err := os.Open(path.Join(request.Image, "manifest.json"))
	if err != nil {
		return fmt.Errorf("opening manifest file: %w", err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer manifestFile.Close()

	var manifest v1.Manifest
	err = json.NewDecoder(manifestFile).Decode(&manifest)
	if err != nil {
		return fmt.Errorf("decoding manifest: %w", err)
	}

	for _, layer := range manifest.Layers {
		layerDirPath := path.Join(containerPath, "layers", layer.Digest.Hex())
		err = os.MkdirAll(layerDirPath, 0755)
		if err != nil {
			return fmt.Errorf("creating layer directory: %w", err)
		}

		tarFile, err := os.Open(path.Join(containerPath, layer.Digest.Hex()))
		if err != nil {
			return fmt.Errorf("opening layer tar file: %w", err)
		}
		//goland:noinspection GoUnhandledErrorResult
		defer tarFile.Close()

		err = archive.Untar(layerDirPath, tarFile)
		if err != nil {
			return fmt.Errorf("untarring layer tar file: %w", err)
		}

		err = os.Remove(path.Join(containerPath, layer.Digest.Hex()))
		if err != nil {
			return fmt.Errorf("removing layer tar file: %w", err)
		}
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
		err := runtime.Start(containerId)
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
	err = runtime.Delete(containerId, true)
	if err != nil {
		return fmt.Errorf("deleting container: %w", err)
	}

	delete(m.knownContainers, request.Id)

	return nil
}
