package guestinit

import (
	"beanstack/internal/guestinit/logging"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func mountEarly(log *logging.Logger) error {
	err := mountAt(log, "devtmpfs", "/dev", "devtmpfs", 0)
	if err != nil {
		return err
	}

	err = mountAt(log, "proc", "/proc", "proc", 0)
	if err != nil {
		return err
	}

	return mountAt(log, "sysfs", "/sys", "sysfs", 0)
}

func mountRuntime(log *logging.Logger) error {
	err := mountAt(log, "devpts", "/dev/pts", "devpts", 0)
	if err != nil {
		return err
	}

	err = mountAt(log, "tmpfs", "/dev/shm", "tmpfs", 0)
	if err != nil {
		return err
	}

	return mountAt(log, "tmpfs", "/run", "tmpfs", 0)
}

func mountAt(log *logging.Logger, source string, target string, fstype string, flags uintptr) error {
	err := os.MkdirAll(target, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	err = unix.Mount(source, target, fstype, flags, "")
	if err != nil {
		return fmt.Errorf("mounting %s on %s: %w", source, target, err)
	}

	log.Infof("mounted %s on %s", source, target)
	return nil
}

func moveEarlyMounts() error {
	for _, dir := range []string{"/dev", "/proc", "/sys"} {
		target := newRoot + dir

		err := os.MkdirAll(target, 0o755)
		if err != nil {
			return fmt.Errorf("creating %s: %w", target, err)
		}

		err = unix.Mount(dir, target, "", unix.MS_MOVE, "")
		if err != nil {
			return fmt.Errorf("moving %s to %s: %w", dir, target, err)
		}
	}

	return nil
}
