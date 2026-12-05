package guestinit

import (
	"beanstack/internal/guestinit/logging"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

func stageOne(base *logging.Logger) {
	log := base.Scoped("stage1")

	log.Infof("starting")

	err := runStageOne(log)

	log.Errorf("%v", err)
	log.Errorf("cannot continue, holding")
	reapForever()
}

func runStageOne(log *logging.Logger) error {
	err := mountEarly(log)
	if err != nil {
		return err
	}

	err = mountAt(log, rootDevice, newRoot, "ext4")
	if err != nil {
		return err
	}

	err = stageBinaries(log)
	if err != nil {
		return err
	}

	err = moveEarlyMounts()
	if err != nil {
		return err
	}

	return switchRoot(log)
}

func stageBinaries(log *logging.Logger) error {
	target := newRoot + "/" + beanstackDir

	err := os.MkdirAll(target, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	err = unix.Mount("tmpfs", target, "tmpfs", 0, "mode=0755")
	if err != nil {
		return fmt.Errorf("mounting tmpfs on %s: %w", target, err)
	}

	err = copyFile(log, "/proc/self/exe", target+"/init")
	if err != nil {
		return err
	}

	log.Infof("staged init in %s", target)

	return nil
}

func copyFile(log *logging.Logger, source string, target string) error {
	in, err := os.Open(source) //nolint:gosec // The source is /proc/self/exe.
	if err != nil {
		return fmt.Errorf("opening %s: %w", source, err)
	}
	defer log.CloseAndLog(in, source)

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755) //nolint:gosec // The copy is the init binary the pivot executes.
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	_, err = io.Copy(out, in)
	if err != nil {
		return errors.Join(fmt.Errorf("copying %s to %s: %w", source, target, err), out.Close())
	}

	err = out.Close()
	if err != nil {
		return fmt.Errorf("closing %s: %w", target, err)
	}

	return nil
}

func switchRoot(log *logging.Logger) error {
	err := unix.Chdir(newRoot)
	if err != nil {
		return fmt.Errorf("changing directory to %s: %w", newRoot, err)
	}

	err = unix.Mount(".", "/", "", unix.MS_MOVE, "")
	if err != nil {
		return fmt.Errorf("moving %s to /: %w", newRoot, err)
	}

	err = unix.Chroot(".")
	if err != nil {
		return fmt.Errorf("chrooting: %w", err)
	}

	err = unix.Chdir("/")
	if err != nil {
		return fmt.Errorf("changing directory to /: %w", err)
	}

	log.Infof("pivoted, executing %s", initPath)

	err = unix.Exec(initPath, []string{initPath, stageTwoArg}, os.Environ())
	if err != nil {
		return fmt.Errorf("executing %s: %w", initPath, err)
	}

	return nil
}

func reapForever() {
	for {
		var status unix.WaitStatus

		_, err := unix.Wait4(-1, &status, 0, nil)
		if err != nil {
			time.Sleep(time.Second)
		}
	}
}
