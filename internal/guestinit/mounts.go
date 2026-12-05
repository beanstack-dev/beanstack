package guestinit

import (
	"beanstack/internal/guestinit/logging"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

type mount struct {
	source string
	target string
	fstype string
}

var earlyMounts = []mount{
	{source: "devtmpfs", target: "/dev", fstype: "devtmpfs"},
	{source: "proc", target: "/proc", fstype: "proc"},
	{source: "sysfs", target: "/sys", fstype: "sysfs"},
}

var runtimeMounts = []mount{
	{source: "devpts", target: "/dev/pts", fstype: "devpts"},
	{source: "tmpfs", target: "/dev/shm", fstype: "tmpfs"},
	{source: "tmpfs", target: "/run", fstype: "tmpfs"},
}

func mountEarly(log *logging.Logger) error {
	return mountAll(log, earlyMounts)
}

func mountRuntime(log *logging.Logger) error {
	return mountAll(log, runtimeMounts)
}

func mountAll(log *logging.Logger, mounts []mount) error {
	for _, m := range mounts {
		err := mountAt(log, m.source, m.target, m.fstype)
		if err != nil {
			return err
		}
	}

	return nil
}

func mountAt(log *logging.Logger, source string, target string, fstype string) error {
	err := os.MkdirAll(target, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	err = unix.Mount(source, target, fstype, 0, "")
	if err != nil {
		return fmt.Errorf("mounting %s on %s: %w", source, target, err)
	}

	log.Infof("mounted %s on %s", source, target)

	return nil
}

func moveEarlyMounts() error {
	for _, m := range earlyMounts {
		target := newRoot + m.target

		err := os.MkdirAll(target, 0o755)
		if err != nil {
			return fmt.Errorf("creating %s: %w", target, err)
		}

		err = unix.Mount(m.target, target, "", unix.MS_MOVE, "")
		if err != nil {
			return fmt.Errorf("moving %s to %s: %w", m.target, target, err)
		}
	}

	return nil
}
