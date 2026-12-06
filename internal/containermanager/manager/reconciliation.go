package manager

import (
	rpcTypes "beanstack/api/types"
	"beanstack/internal/shared/logging"
	"beanstack/oci/runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"
)

func (m *manager) getContainerConfig(id uuid.UUID) (ContainerConfig, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	cfg, ok := m.containers[id]

	return cfg, ok
}

func (m *manager) setContainerConfig(id uuid.UUID, cfg ContainerConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.containers[id] = cfg
}

func (m *manager) deleteContainerConfig(id uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.containers, id)
}

func (m *manager) CreateContainer(ctx context.Context, id uuid.UUID, cfg ContainerConfig) (int, error) {
	lock := m.containerLock(id)
	lock.Lock()
	defer lock.Unlock()

	m.setContainerConfig(id, cfg)

	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable, logging.Logger)

	err := m.ensureExists(ctx, ociRuntime, id, cfg)
	if err != nil {
		return 0, err
	}

	state, err := ociRuntime.State(id.String())
	if err != nil {
		return 0, fmt.Errorf("getting container state: %w", err)
	}

	return state.Pid, nil
}

func (m *manager) ModifyContainer(id uuid.UUID, spec *rpcTypes.ContainerSpec) error {
	lock := m.containerLock(id)
	lock.Lock()
	defer lock.Unlock()

	cfg, ok := m.getContainerConfig(id)
	if !ok {
		return fmt.Errorf("unknown container %s", id)
	}

	cfg.ContainerSpec = spec
	m.setContainerConfig(id, cfg)

	return nil
}

func (m *manager) volumeMountPath(name string, index int) string {
	return path.Join(m.ociRuntimeStorageDirectory, name, "volumes", fmt.Sprintf("%d", index))
}

func (m *manager) unmountVolumeMounts(name string) {
	volumesDir := path.Join(m.ociRuntimeStorageDirectory, name, "volumes")

	entries, err := os.ReadDir(volumesDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		_ = unix.Unmount(path.Join(volumesDir, entry.Name()), 0)
	}
}

func (m *manager) StartContainer(ctx context.Context, id uuid.UUID, mounts []VolumeMount) error {
	lock := m.containerLock(id)
	lock.Lock()
	defer lock.Unlock()

	cfg, ok := m.getContainerConfig(id)
	if !ok {
		return fmt.Errorf("unknown container %s", id)
	}

	cfg.Mounts = mounts
	m.setContainerConfig(id, cfg)

	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable, logging.Logger)

	err := m.ensureExists(ctx, ociRuntime, id, cfg)
	if err != nil {
		return fmt.Errorf("creating container: %w", err)
	}

	err = m.ensureContainerRunning(ociRuntime, id)
	if err != nil {
		return err
	}

	m.eventHandler.HandleEvent(ContainerStartedEvent{
		InstanceID: id,
		Timestamp:  m.clock.Now(),
	})

	return nil
}

func (m *manager) StopContainer(id uuid.UUID) error {
	lock := m.containerLock(id)
	lock.Lock()
	defer lock.Unlock()

	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable, logging.Logger)

	_, ok := m.getContainerConfig(id)
	if !ok {
		_, err := ociRuntime.State(id.String())
		if err != nil {
			return nil
		}
	}

	err := m.ensureContainerStopped(ociRuntime, id)
	if err != nil {
		return err
	}

	m.eventHandler.HandleEvent(ContainerStoppedEvent{
		InstanceID: id,
		Timestamp:  m.clock.Now(),
	})

	return nil
}

func (m *manager) RestartContainer(id uuid.UUID) error {
	lock := m.containerLock(id)
	lock.Lock()
	defer lock.Unlock()

	_, ok := m.getContainerConfig(id)
	if !ok {
		return fmt.Errorf("unknown container %s", id)
	}

	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable, logging.Logger)

	err := m.ensureContainerStopped(ociRuntime, id)
	if err != nil {
		return fmt.Errorf("stopping container: %w", err)
	}

	err = m.ensureContainerRunning(ociRuntime, id)
	if err != nil {
		return fmt.Errorf("starting container: %w", err)
	}

	m.eventHandler.HandleEvent(ContainerRestartedEvent{
		InstanceID: id,
		Timestamp:  m.clock.Now(),
	})

	return nil
}

func (m *manager) DeleteContainer(id uuid.UUID) error {
	lock := m.containerLock(id)
	lock.Lock()
	defer lock.Unlock()

	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable, logging.Logger)

	err := m.ensureContainerDeleted(ociRuntime, id)
	if err != nil {
		return err
	}

	m.deleteContainerConfig(id)

	return nil
}

func (m *manager) ListContainerStates() []ContainerStateInfo {
	m.mu.RLock()

	ids := make([]uuid.UUID, 0, len(m.containers))
	for id := range m.containers {
		ids = append(ids, id)
	}

	m.mu.RUnlock()

	ociRuntime := runtime.NewRuncRuntime(m.ociRuntimeExecutable, logging.Logger)

	states := make([]ContainerStateInfo, 0, len(ids))

	for _, id := range ids {
		state, err := ociRuntime.State(id.String())
		if err != nil {
			states = append(states, ContainerStateInfo{ID: id, State: ContainerPowerUnknown})
			continue
		}

		states = append(states, ContainerStateInfo{ID: id, State: mapOciState(state.Status)})
	}

	return states
}

func mapOciState(status specs.ContainerState) ContainerPowerState {
	switch status {
	case specs.StateRunning:
		return ContainerPowerRunning
	case specs.StateCreated, specs.StateStopped:
		return ContainerPowerStopped
	case "paused":
		return ContainerPowerPaused
	default:
		return ContainerPowerUnknown
	}
}

func (m *manager) ensureExists(ctx context.Context, ociRuntime runtime.Runtime, id uuid.UUID, cfg ContainerConfig) error {
	containerID := id.String()

	if _, err := ociRuntime.State(containerID); err == nil {
		return nil
	}

	return m.createContainer(ctx, ociRuntime, id, cfg)
}

func mountLoop(fsType string, source string, target string) error {
	cmd := exec.Command("mount", "-o", "loop,ro", "-t", fsType, source, target) //nolint:gosec // Arguments are beanstack-built paths, and exec runs no shell.
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("running mount: %w", err)
	}

	return nil
}

func (m *manager) createContainer(ctx context.Context, crun runtime.Runtime, id uuid.UUID, cfg ContainerConfig) error {
	name := id.String()

	var imageConfig v1.Image
	if cfg.ImageMetadata != "" {
		err := json.Unmarshal([]byte(cfg.ImageMetadata), &imageConfig)
		if err != nil {
			return fmt.Errorf("parsing image metadata: %w", err)
		}
	}

	m.unmountVolumeMounts(name)
	_ = unix.Unmount(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), 0)
	_ = unix.Unmount(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "lower-idmapped"), 0)
	_ = unix.Unmount(path.Join(m.ociContainerStorageDirectory, name, "lower"), 0)

	err := os.RemoveAll(path.Join(m.ociRuntimeStorageDirectory, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing existing container runtime directory: %w", err)
	}

	lowerPath := path.Join(m.ociContainerStorageDirectory, name, "lower")

	err = os.MkdirAll(lowerPath, 0o755)
	if err != nil {
		return fmt.Errorf("creating container lower directory: %w", err)
	}

	err = mountLoop("erofs", cfg.Image, lowerPath)
	if err != nil {
		return fmt.Errorf("mounting image: %w", err)
	}

	rootPath := lowerPath

	if !cfg.ReadonlyRootFs {
		idMappedLowerPath := path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "lower-idmapped")

		err = idmapMountClone(lowerPath, idMappedLowerPath, cfg.UIDGidMapBase, cfg.UIDGidMapBase)
		if err != nil {
			return fmt.Errorf("id-mapping container image: %w", err)
		}

		err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "work"), 0o755)
		if err != nil {
			return fmt.Errorf("creating container work directory: %w", err)
		}

		err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "upper"), 0o755)
		if err != nil {
			return fmt.Errorf("creating container upper directory: %w", err)
		}

		err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), 0o755)
		if err != nil {
			return fmt.Errorf("creating container merged directory: %w", err)
		}

		opts := fmt.Sprintf(
			"lowerdir=%s,upperdir=%s,workdir=%s",
			idMappedLowerPath,
			path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "upper"),
			path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "work"),
		)

		err = unix.Mount("overlay", path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), "overlay", 0, opts)
		if err != nil {
			return fmt.Errorf("mounting overlay: %w", err)
		}

		rootPath = path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged")
	}

	if len(cfg.DNSNameservers) > 0 {
		if cfg.ReadonlyRootFs {
			logging.Logger.Warnf("container %s has dns nameservers but a readonly rootfs, not writing resolv.conf", name)
		} else {
			err = writeResolvConf(rootPath, cfg.DNSNameservers, cfg.UIDGidMapBase)
			if err != nil {
				return fmt.Errorf("writing resolv.conf: %w", err)
			}
		}
	}

	err = os.MkdirAll(path.Join(m.ociRuntimeStorageDirectory, name, "bundle"), 0o755)
	if err != nil {
		return fmt.Errorf("creating container bundle directory: %w", err)
	}

	err = unix.Symlink(
		rootPath,
		path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "rootfs"),
	)
	if err != nil {
		return fmt.Errorf("creating container rootfs symlink: %w", err)
	}

	var args []string

	args = append(args, imageConfig.Config.Entrypoint...)
	args = append(args, imageConfig.Config.Cmd...)

	cwd := imageConfig.Config.WorkingDir
	if cwd == "" {
		cwd = "/"
	}

	spec := &specs.Spec{
		Version:  specs.Version,
		Hostname: name,

		Root: &specs.Root{
			Path:     path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "rootfs"),
			Readonly: cfg.ReadonlyRootFs,
		},

		Process: &specs.Process{
			Args: args,
			Cwd:  cwd,
			Env:  imageConfig.Config.Env,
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
				{Type: specs.UserNamespace},
			},

			UIDMappings: []specs.LinuxIDMapping{
				{ContainerID: 0, HostID: cfg.UIDGidMapBase, Size: 65536},
			},
			GIDMappings: []specs.LinuxIDMapping{
				{ContainerID: 0, HostID: cfg.UIDGidMapBase, Size: 65536},
			},
		},

		Mounts: []specs.Mount{
			{Destination: "/proc", Type: "proc", Source: "proc"},
			{Destination: "/sys", Type: "sysfs", Source: "sysfs", Options: []string{"ro"}},
			{Destination: "/dev/pts", Type: "devpts", Source: "devpts", Options: []string{"newinstance", "ptmxmode=0666", "mode=0620"}},
		},
	}

	for index, mount := range cfg.Mounts {
		idmappedPath := m.volumeMountPath(name, index)

		err = idmapMountClone(mount.SourcePath, idmappedPath, cfg.UIDGidMapBase, cfg.UIDGidMapBase)
		if err != nil {
			return fmt.Errorf("id-mapping volume mount %q: %w", mount.SourcePath, err)
		}

		spec.Mounts = append(spec.Mounts, specs.Mount{
			Destination: mount.Destination,
			Type:        "bind",
			Source:      idmappedPath,
			Options:     []string{"rbind", "rw"},
		})
	}

	m.applyBundleOverrides(spec, cfg)

	if len(spec.Process.Args) == 0 {
		return fmt.Errorf("no entrypoint or cmd specified in container image or process spec")
	}

	bundleFile, err := os.Create(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "config.json")) //nolint:gosec // The path is the storage directory and a container uuid.
	if err != nil {
		return fmt.Errorf("creating container config file: %w", err)
	}
	defer logging.CloseAndLog(ctx, bundleFile, "container config file")

	err = json.NewEncoder(bundleFile).Encode(spec)
	if err != nil {
		return fmt.Errorf("encoding container spec: %w", err)
	}

	err = bundleFile.Close()
	if err != nil {
		return fmt.Errorf("closing container config file: %w", err)
	}

	var (
		ioOptions runtime.IoOption
		recCh     runtime.PtyReceiver
		errCh     chan error
	)
	if spec.Process.Terminal {
		ioOptions, recCh, errCh = runtime.PtyIo(logging.Logger)
	} else {
		logFile, err := os.Create(path.Join(m.ociRuntimeStorageDirectory, name, "bundle", "log.txt")) //nolint:gosec // The path is the storage directory and a container uuid.
		if err != nil {
			return fmt.Errorf("creating container log file: %w", err)
		}

		err = logFile.Chown(int(cfg.UIDGidMapBase), int(cfg.UIDGidMapBase))
		if err != nil {
			return fmt.Errorf("chowning container log file: %w", err)
		}

		ioOptions = runtime.PipeIo(nil, logFile, logFile)
	}

	_ = crun.Delete(name, true)

	err = crun.Create(name, path.Join(m.ociRuntimeStorageDirectory, name, "bundle"), &runtime.CreateOpts{
		IoOptions: ioOptions,
	})
	if err != nil {
		return fmt.Errorf("creating container with crun: %w", err)
	}

	var ptmx *os.File

	if spec.Process.Terminal {
		select {
		case err = <-errCh:
			if err != nil {
				return fmt.Errorf("pty io error: %w", err)
			}

		case recFile := <-recCh:
			ptmx = recFile

		case <-time.Tick(time.Second * 10):
			return fmt.Errorf("pty io timeout: container did not send a pty fd within 10 seconds")
		}
	}

	container := knownContainer{
		id: id,
	}

	if ptmx != nil {
		container.ptmx = newDrainer(ptmx)
	}

	m.mu.Lock()
	m.knownContainers[id] = container
	m.mu.Unlock()

	return nil
}

func writeResolvConf(rootPath string, nameservers []string, uidGidMapBase uint32) error {
	etcPath := path.Join(rootPath, "etc")

	err := os.MkdirAll(etcPath, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", etcPath, err)
	}

	var content strings.Builder
	for _, nameserver := range nameservers {
		content.WriteString("nameserver " + nameserver + "\n")
	}

	resolvConfPath := path.Join(etcPath, "resolv.conf")

	err = os.Remove(resolvConfPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing %s: %w", resolvConfPath, err)
	}

	err = os.WriteFile(resolvConfPath, []byte(content.String()), 0o644)
	if err != nil {
		return fmt.Errorf("writing %s: %w", resolvConfPath, err)
	}

	err = os.Chown(resolvConfPath, int(uidGidMapBase), int(uidGidMapBase))
	if err != nil {
		return fmt.Errorf("chowning %s: %w", resolvConfPath, err)
	}

	return nil
}

const serialNumberEnvVar = "BEANSTACK_INSTANCE_SERIAL_NUMBER"

func (m *manager) applyBundleOverrides(spec *specs.Spec, cfg ContainerConfig) {
	if cfg.Hostname != "" {
		spec.Hostname = cfg.Hostname
	}

	if cfg.Process != nil {
		if len(cfg.Process.Args) > 0 {
			spec.Process.Args = cfg.Process.Args
		}

		if cfg.Process.Cwd != "" {
			spec.Process.Cwd = cfg.Process.Cwd
		}

		if len(cfg.Process.Env) > 0 {
			for _, key := range slices.Sorted(maps.Keys(cfg.Process.Env)) {
				spec.Process.Env = slices.DeleteFunc(spec.Process.Env, func(entry string) bool {
					return strings.HasPrefix(entry, key+"=")
				})
				spec.Process.Env = append(spec.Process.Env, key+"="+cfg.Process.Env[key])
			}
		}

		if cfg.Process.Terminal != nil {
			spec.Process.Terminal = cfg.Process.Terminal.Value
		}

		if cfg.Process.NoNewPrivileges != nil {
			spec.Process.NoNewPrivileges = cfg.Process.NoNewPrivileges.Value
		}
	}

	if cfg.SerialNumber != "" {
		spec.Process.Env = slices.DeleteFunc(spec.Process.Env, func(entry string) bool {
			return strings.HasPrefix(entry, serialNumberEnvVar+"=")
		})
		spec.Process.Env = append(spec.Process.Env, serialNumberEnvVar+"="+cfg.SerialNumber)
	}
}

func (m *manager) ensureContainerRunning(runtime runtime.Runtime, id uuid.UUID) error {
	containerID := id.String()

	state, err := runtime.State(containerID)
	if err != nil {
		return fmt.Errorf("getting container state: %w", err)
	}

	switch state.Status {
	case specs.StateRunning:
		return nil

	case specs.StateCreated, specs.StateStopped:
		err := runtime.Start(containerID)
		if err != nil {
			return fmt.Errorf("starting container: %w", err)
		}

		return nil

	default:
		return fmt.Errorf("unsupported container state: %s", state.Status)
	}
}

func (m *manager) ensureContainerStopped(runtime runtime.Runtime, id uuid.UUID) error {
	containerID := id.String()

	state, err := runtime.State(containerID)
	if err != nil {
		return fmt.Errorf("getting container state: %w", err)
	}

	switch state.Status {
	case specs.StateStopped, specs.StateCreated:
		return nil

	case specs.StateRunning:
		err := runtime.Kill(containerID, unix.SIGKILL)
		if err != nil {
			return fmt.Errorf("stopping container: %w", err)
		}

		return nil

	default:
		return fmt.Errorf("unsupported container state: %s", state.Status)
	}
}

func (m *manager) ensureContainerDeleted(runtime runtime.Runtime, id uuid.UUID) error {
	containerID := id.String()

	if state, err := runtime.State(containerID); err == nil {
		if state.Status == specs.StateRunning {
			return fmt.Errorf("container is not stopped")
		}

		err = runtime.Delete(containerID, true)
		if err != nil {
			return fmt.Errorf("deleting container: %w", err)
		}
	}

	name := containerID
	m.unmountVolumeMounts(name)
	_ = unix.Unmount(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "merged"), 0)
	_ = unix.Unmount(path.Join(m.ociRuntimeStorageDirectory, name, "rootfs", "lower-idmapped"), 0)
	_ = unix.Unmount(path.Join(m.ociContainerStorageDirectory, name, "lower"), 0)
	_ = os.RemoveAll(path.Join(m.ociRuntimeStorageDirectory, name))
	_ = os.RemoveAll(path.Join(m.ociContainerStorageDirectory, name))

	m.mu.Lock()
	delete(m.knownContainers, id)
	m.mu.Unlock()

	return nil
}
