package main

import (
	"beanstack/internal/dhcpclient"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

const (
	stageTwoArg = "--stage2"
	dhcpArg     = "--dhcp"
	sshdArg     = "--sshd"

	dhcpRequestTimeout = 10 * time.Second

	newRoot      = "/rootfs"
	beanstackDir = ".beanstack"
	initPath     = "/" + beanstackDir + "/init"

	rootDevice = "/dev/vda"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == stageTwoArg {
		stageTwo()
		return
	}

	if len(os.Args) > 1 && os.Args[1] == dhcpArg {
		runDhcp(os.Args[2:])
		return
	}

	if len(os.Args) > 1 && os.Args[1] == sshdArg {
		runSshd()
		return
	}

	stageOne()
}

func stageOne() {
	logf("stage 1: starting")

	err := runStageOne()
	if err != nil {
		logf("stage 1: %v", err)
		logf("stage 1: cannot continue, holding")
		reapForever()
		return
	}
}

func runStageOne() error {
	err := mountEarly()
	if err != nil {
		return err
	}

	err = mountAt(rootDevice, newRoot, "ext4", 0)
	if err != nil {
		return err
	}

	err = stageBinaries()
	if err != nil {
		return err
	}

	err = moveEarlyMounts()
	if err != nil {
		return err
	}

	return switchRoot()
}

func mountEarly() error {
	err := mountAt("devtmpfs", "/dev", "devtmpfs", 0)
	if err != nil {
		return err
	}

	err = mountAt("proc", "/proc", "proc", 0)
	if err != nil {
		return err
	}

	return mountAt("sysfs", "/sys", "sysfs", 0)
}

func stageBinaries() error {
	target := newRoot + "/" + beanstackDir

	err := os.MkdirAll(target, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	err = unix.Mount("tmpfs", target, "tmpfs", 0, "mode=0755")
	if err != nil {
		return fmt.Errorf("mounting tmpfs on %s: %w", target, err)
	}

	err = copyFile("/proc/self/exe", target+"/init")
	if err != nil {
		return err
	}

	logf("stage 1: staged init in %s", target)
	return nil
}

func copyFile(source string, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("opening %s: %w", source, err)
	}
	defer in.Close()

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	if err != nil {
		return fmt.Errorf("copying %s to %s: %w", source, target, err)
	}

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

func switchRoot() error {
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

	logf("stage 1: pivoted, executing %s", initPath)

	err = unix.Exec(initPath, []string{initPath, stageTwoArg}, os.Environ())
	if err != nil {
		return fmt.Errorf("executing %s: %w", initPath, err)
	}

	return nil
}

func stageTwo() {
	logf("stage 2: starting as pid %d", os.Getpid())

	err := mountRuntime()
	if err != nil {
		logf("stage 2: %v", err)
	}

	reportRoot()

	var config *cloudConfig

	hasSeed := mountCloudInitSeed()
	if hasSeed {
		config = provision()
	}

	r := newReaper()

	interfaces, err := bringLinksUp()
	if err != nil {
		logf("stage 2: %v", err)
	}

	if hasSeed {
		interfaces = configureNetwork(interfaces)
	}

	if len(interfaces) == 0 {
		logf("stage 2: no interfaces left for dhcp")
	} else {
		argv := append([]string{initPath, dhcpArg}, interfaces...)
		go r.supervise("dhcp", argv)
	}

	go r.supervise("sshd", []string{initPath, sshdArg})

	if hasSeed {
		go func() {
			if config != nil {
				runCommands(config.RunCmd)
			}

			startWorkload(r)
		}()
	}

	r.run()
}

func bringLinksUp() ([]string, error) {
	links, err := netlink.LinkList()
	if err != nil {
		return nil, fmt.Errorf("listing links: %w", err)
	}

	configurable := make([]string, 0, len(links))

	for _, link := range links {
		name := link.Attrs().Name

		err = netlink.LinkSetUp(link)
		if err != nil {
			return nil, fmt.Errorf("bringing up %s: %w", name, err)
		}

		logf("brought up %s", name)

		if link.Attrs().Flags&net.FlagLoopback != 0 {
			continue
		}

		configurable = append(configurable, name)
	}

	return configurable, nil
}

func runDhcp(interfaces []string) {
	logging.Init(false)

	if len(interfaces) == 0 {
		logf("dhcp: no interfaces given")
		os.Exit(1)
	}

	err := dhcpclient.Run(context.Background(), interfaces, dhcpRequestTimeout)
	if err != nil {
		logf("dhcp: %v", err)
		os.Exit(1)
	}
}

func mountRuntime() error {
	err := mountAt("devpts", "/dev/pts", "devpts", 0)
	if err != nil {
		return err
	}

	err = mountAt("tmpfs", "/dev/shm", "tmpfs", 0)
	if err != nil {
		return err
	}

	return mountAt("tmpfs", "/run", "tmpfs", 0)
}

func mountAt(source string, target string, fstype string, flags uintptr) error {
	err := os.MkdirAll(target, 0o755)
	if err != nil {
		return fmt.Errorf("creating %s: %w", target, err)
	}

	err = unix.Mount(source, target, fstype, flags, "")
	if err != nil {
		return fmt.Errorf("mounting %s on %s: %w", source, target, err)
	}

	logf("mounted %s on %s", source, target)
	return nil
}

func reportRoot() {
	entries, err := os.ReadDir("/")
	if err != nil {
		logf("stage 2: reading /: %v", err)
		return
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	logf("stage 2: / has %d entries: %v", len(names), names)
}

func logf(format string, args ...any) {
	fmt.Printf("beanstack-guest-init: "+format+"\n", args...)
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
