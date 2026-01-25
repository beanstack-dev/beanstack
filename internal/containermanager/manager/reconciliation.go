package manager

import (
	"archive/tar"
	rpcTypes "beanstack/api/types"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/types"
	"beanstack/oci/download"
	"beanstack/oci/runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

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
		/*logging.Logger.Infof("Container does not exist, creating it: %v", request.Id)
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

		err = m.createContainer(runtime, request)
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

func (m *manager) createContainer(crun runtime.Runtime, request ReconcileContainerRequest) error {
	name := request.Id.String()

	_ = unix.Unmount(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), 0)

	var manifest v1.Manifest
	manifestFile, err := os.Open(path.Join(m.ociContainerStorageDirectory, name, "manifest.json"))
	if err != nil {
		return fmt.Errorf("opening manifest file: %w", err)
	}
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
		},
	}

	m.applyBundleOverrides(spec, request)

	bundleFile, err := os.Create(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "config.json"))
	if err != nil {
		return fmt.Errorf("creating container config file: %w", err)
	}
	defer bundleFile.Close()

	err = json.NewEncoder(bundleFile).Encode(spec)
	if err != nil {
		return fmt.Errorf("encoding container spec: %w", err)
	}

	_ = os.Remove(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "log.txt"))
	_ = crun.Delete(name, true)

	fmt.Println("Creating container log file...")
	logFile, err := os.Create(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "log.txt"))
	if err != nil {
		return fmt.Errorf("creating container log file: %w", err)
	}

	fmt.Println("Creating container...")
	err = crun.Create(name, path.Join(m.ociRuntimeStorageDirectory, name, "bundle"), &runtime.CreateOpts{
		IoOptions: runtime.PipeIo(nil, logFile, logFile),
	})
	if err != nil {
		return fmt.Errorf("creating container with crun: %w", err)
	}

	fmt.Println("Starting container...")
	err = crun.Start(name)
	if err != nil {
		return fmt.Errorf("starting container with crun: %w", err)
	}

	fmt.Println("Container started successfully")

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
	imageRef, err := download.ParseImageRef(request.Image)
	if err != nil {
		return fmt.Errorf("parsing oci image ref: %w", err)
	}

	hash := imageRef.Hash()

	imageStoragePath := path.Join(m.ociImageStorageDirectory, hash)
	containerPath := path.Join(m.ociContainerStorageDirectory, request.Id.String())

	err = os.RemoveAll(containerPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing existing container directory: %w", err)
	}
	err = os.MkdirAll(containerPath, 0755)
	if err != nil {
		return fmt.Errorf("creating container directory: %w", err)
	}

	err = os.CopyFS(containerPath, os.DirFS(imageStoragePath))
	if err != nil {
		return fmt.Errorf("copying image to container directory: %w", err)
	}

	manifestFile, err := os.Open(path.Join(imageStoragePath, "manifest.json"))
	if err != nil {
		return fmt.Errorf("opening manifest file: %w", err)
	}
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
		defer tarFile.Close()

		err = Untar(layerDirPath, tarFile)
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

func Untar(dst string, r io.Reader) error {
	tr := tar.NewReader(r)

	for {
		header, err := tr.Next()

		switch {

		// if no more files are found return
		case err == io.EOF:
			return nil

		// return any other error
		case err != nil:
			return err

		// if the header is nil, just skip it (not sure how this happens)
		case header == nil:
			continue
		}

		// the target location where the dir/file should be created
		target := filepath.Join(dst, header.Name)

		// the following switch could also be done using fi.Mode(), not sure if there
		// a benefit of using one vs. the other.
		// fi := header.FileInfo()

		// check the file type
		switch header.Typeflag {

		// if its a dir and it doesn't exist create it
		case tar.TypeDir:
			if _, err := os.Stat(target); err != nil {
				if err := os.MkdirAll(target, 0755); err != nil {
					return err
				}
			}

		case tar.TypeSymlink:
			err := os.Symlink(header.Linkname, target)
			if err != nil {
				return err
			}

		// if it's a file create it
		case tar.TypeReg:
			f, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode))
			if err != nil {
				return err
			}

			// copy over contents
			if _, err := io.Copy(f, tr); err != nil {
				return err
			}

			// manually close here after each file operation; defering would cause each file close
			// to wait until all operations have completed.
			_ = f.Close()

		case tar.TypeLink:
			err := os.Link(filepath.Join(dst, header.Linkname), target)
			if err != nil {
				return err
			}

		default:
			fmt.Printf("unknown file type %v in tar header\n", header.Typeflag)
		}
	}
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

	return nil
}
