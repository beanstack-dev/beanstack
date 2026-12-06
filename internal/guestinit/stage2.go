package guestinit

import (
	"beanstack/internal/guestinit/cloudinit"
	"beanstack/internal/guestinit/logging"
	"beanstack/internal/guestinit/reaper"
	"beanstack/internal/guestinit/seed"
	"beanstack/internal/guestinit/workload"
	"fmt"
	"net"
	"os"

	"github.com/The127/go-clock"
	"github.com/vishvananda/netlink"
)

func stageTwo(base *logging.Logger, clk clock.Service) {
	log := base.Scoped("stage2")

	log.Infof("starting as pid %d", os.Getpid())

	err := mountRuntime(log)
	if err != nil {
		log.Errorf("%v", err)
	}

	reportRoot(log)

	s := mountSeed(base)

	config := &cloudinit.Config{}
	if s != nil {
		config = cloudinit.Provision(base, s)
	}

	r := reaper.New(base)

	interfaces, err := bringLinksUp(base.Scoped("network"))
	if err != nil {
		log.Errorf("%v", err)
	}

	if s != nil {
		interfaces = cloudinit.ConfigureNetwork(base, s, interfaces)
	}

	if len(interfaces) == 0 {
		log.Warnf("no interfaces left for dhcp")
	} else {
		argv := append([]string{initPath, dhcpArg}, interfaces...)
		go r.Supervise("dhcp", argv)
	}

	go r.Supervise("sshd", []string{initPath, sshdArg})

	if s != nil {
		go func() {
			cloudinit.RunCommands(base, clk, s, config.RunCmd)
			workload.Start(base, r, s)
		}()
	}

	r.Run()
}

func mountSeed(base *logging.Logger) *seed.Seed {
	log := base.Scoped("provision")

	s, err := seed.Mount()
	if err != nil {
		log.Infof("%v", err)
		return nil
	}

	log.Infof("mounted cloud-init seed from %s", s.Device)

	return s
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
			log.Errorf("bringing up %s: %v", name, err)
			continue
		}

		log.Infof("brought up %s", name)

		if link.Attrs().Flags&net.FlagLoopback != 0 {
			continue
		}

		configurable = append(configurable, name)
	}

	return configurable, nil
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
