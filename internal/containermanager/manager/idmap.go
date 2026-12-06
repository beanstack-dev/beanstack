package manager

import (
	"beanstack/internal/shared/logging"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

const IDMapHelperArg = "__idmap-helper"

func idmapMountClone(sourcePath string, targetPath string, uidBase uint32, gidBase uint32) error {
	nsFd, cleanup, err := createIDMappingNamespace(uidBase, gidBase)
	if err != nil {
		return fmt.Errorf("creating id-mapping namespace: %w", err)
	}
	defer cleanup()

	treeFd, err := unix.OpenTree(unix.AT_FDCWD, sourcePath, unix.OPEN_TREE_CLONE|unix.OPEN_TREE_CLOEXEC|unix.AT_RECURSIVE)
	if err != nil {
		return fmt.Errorf("cloning mount tree for %s: %w", sourcePath, err)
	}

	defer func() {
		err := unix.Close(treeFd)
		if err != nil {
			logging.Logger.Debugf("closing mount tree fd: %s", err)
		}
	}()

	err = unix.MountSetattr(treeFd, "", unix.AT_EMPTY_PATH, &unix.MountAttr{
		Attr_set:  unix.MOUNT_ATTR_IDMAP,
		Userns_fd: uint64(nsFd), //nolint:gosec // File descriptors are never negative.
	})
	if err != nil {
		return fmt.Errorf("id-mapping mount for %s: %w", sourcePath, err)
	}

	err = os.MkdirAll(targetPath, 0o755)
	if err != nil {
		return fmt.Errorf("creating mount target %s: %w", targetPath, err)
	}

	err = unix.MoveMount(treeFd, "", unix.AT_FDCWD, targetPath, unix.MOVE_MOUNT_F_EMPTY_PATH)
	if err != nil {
		return fmt.Errorf("attaching id-mapped mount at %s: %w", targetPath, err)
	}

	return nil
}

func createIDMappingNamespace(uidBase uint32, gidBase uint32) (int, func(), error) {
	cmd := exec.Command("/proc/self/exe", IDMapHelperArg)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: int(uidBase), Size: 65536},
		},
		GidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: int(gidBase), Size: 65536},
		},
	}

	err := cmd.Start()
	if err != nil {
		return 0, nil, fmt.Errorf("starting id-mapping helper process: %w", err)
	}

	reap := func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}

	nsFd, err := unix.Open(fmt.Sprintf("/proc/%d/ns/user", cmd.Process.Pid), unix.O_RDONLY, 0)
	if err != nil {
		reap()
		return 0, nil, fmt.Errorf("opening user namespace of helper process: %w", err)
	}

	return nsFd, func() {
		err := unix.Close(nsFd)
		if err != nil {
			logging.Logger.Debugf("closing id mapping namespace fd: %s", err)
		}

		reap()
	}, nil
}
