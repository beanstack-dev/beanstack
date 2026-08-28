package main

import (
	"beanstack/internal/dhcpclient"
	"beanstack/internal/guestinit/logging"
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
	base := logging.New(os.Stdout)

	if len(os.Args) > 1 && os.Args[1] == stageTwoArg {
		stageTwo(base)
		return
	}

	if len(os.Args) > 1 && os.Args[1] == dhcpArg {
		runDhcp(base.Scoped("dhcp"), os.Args[2:])
		return
	}

	if len(os.Args) > 1 && os.Args[1] == sshdArg {
		runSshd(base.Scoped("sshd"))
		return
	}

	stageOne(base.Scoped("stage1"))
}

func stageOne(log *logging.Logger) {
	log.Infof("starting")

	err := runStageOne(log)
	if err != nil {
		log.Errorf("%v", err)
		log.Errorf("cannot continue, holding")
		reapForever()
		return
	}
}

func runStageOne(log *logging.Logger) error {
	err := mountEarly(log)
	if err != nil {
		return err
	}

	err = mountAt(log, rootDevice, newRoot, "ext4", 0)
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

	err = copyFile("/proc/self/exe", target+"/init")
	if err != nil {
		return err
	}

	log.Infof("staged init in %s", target)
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

func stageTwo(base *logging.Logger) {
	log := base.Scoped("stage2")

	log.Infof("starting as pid %d", os.Getpid())

	err := mountRuntime(log)
	if err != nil {
		log.Errorf("%v", err)
	}

	reportRoot(log)

	provisionLog := base.Scoped("provision")
	networkLog := base.Scoped("network")

	var config *cloudConfig

	hasSeed := mountCloudInitSeed(provisionLog)
	if hasSeed {
		config = provision(provisionLog)
	}

	r := newReaper(base)

	interfaces, err := bringLinksUp(networkLog)
	if err != nil {
		log.Errorf("%v", err)
	}

	if hasSeed {
		interfaces = configureNetwork(networkLog, interfaces)
	}

	if len(interfaces) == 0 {
		log.Warnf("no interfaces left for dhcp")
	} else {
		argv := append([]string{initPath, dhcpArg}, interfaces...)
		go r.supervise("dhcp", argv)
	}

	go r.supervise("sshd", []string{initPath, sshdArg})

	if hasSeed {
		go func() {
			if config != nil {
				runCommands(base.Scoped("runcmd"), config.RunCmd)
			}

			startWorkload(base.Scoped("workload"), r)
		}()
	}

	r.run()
}

func bringLinksUp(log *logging.Logger) ([]string, error) {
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

		log.Infof("brought up %s", name)

		if link.Attrs().Flags&net.FlagLoopback != 0 {
			continue
		}

		configurable = append(configurable, name)
	}

	return configurable, nil
}

func runDhcp(log *logging.Logger, interfaces []string) {
	if len(interfaces) == 0 {
		log.Errorf("no interfaces given")
		os.Exit(1)
	}

	err := dhcpclient.Run(context.Background(), log, interfaces, dhcpRequestTimeout)
	if err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}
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

func reportRoot(log *logging.Logger) {
	entries, err := os.ReadDir("/")
	if err != nil {
		log.Errorf("reading /: %v", err)
		return
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	log.Infof("/ has %d entries: %v", len(names), names)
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
