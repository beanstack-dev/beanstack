package main

import (
	"beanstack/internal/netnshelper/args"
	"beanstack/internal/utils/logging"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"runtime"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func main() {
	args.Parse()
	logging.Init(args.IsProduction())

	runtime.LockOSThread()

	if args.Delete() {
		err := delete()
		if err != nil {
			logging.Logger.Fatalf("delete failed: %v", err)
		}
	} else {
		err := configure()
		if err != nil {
			logging.Logger.Fatalf("configure failed: %v", err)
		}
	}
}

func configure() error {
	outsideNamespaceFile, err := os.Open("/proc/self/ns/net")
	if err != nil {
		return fmt.Errorf("opening /proc/self/ns/net: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer outsideNamespaceFile.Close()

	netnsFile, err := os.OpenFile(args.NetnsPath(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0444)
	switch {
	case errors.Is(err, fs.ErrExist):
		netnsFile, err := os.Open(args.NetnsPath())
		if err != nil {
			return fmt.Errorf("opening %s: %w", args.NetnsPath(), err)
		}

		//goland:noinspection GoUnhandledErrorResult
		defer netnsFile.Close()

		err = unix.Setns(int(netnsFile.Fd()), unix.CLONE_NEWNET)
		if err != nil {
			return fmt.Errorf("entering existing network namespace: %w", err)
		}

	case err == nil:
		err := netnsFile.Close()
		if err != nil {
			return fmt.Errorf("closing netns file: %w", err)
		}

		err = unix.Unshare(unix.CLONE_NEWNET)
		if err != nil {
			return fmt.Errorf("entering new network namespace: %w", err)
		}

		err = unix.Mount("/proc/self/ns/net", args.NetnsPath(), "nsfs", unix.MS_BIND, "")
		if err != nil {
			return fmt.Errorf("bind-mounting network namespace to %s: %w", args.NetnsPath(), err)
		}

	default:
		return fmt.Errorf("creating %s: %w", args.NetnsPath(), err)
	}

	vnet, err := netlink.LinkByName("vnet")
	if errIsLinkNotFound(err) {
		vethAttrs := netlink.NewLinkAttrs()
		vethAttrs.Name = "vnet"
		newVeth := netlink.NewVeth(vethAttrs)
		newVeth.PeerName = args.VethOutsideName()
		newVeth.PeerNamespace = netlink.NsFd(outsideNamespaceFile.Fd())

		err := netlink.LinkAdd(newVeth)
		if err != nil {
			return fmt.Errorf("creating veth: %w", err)
		}

		vnet, err = netlink.LinkByName("vnet")
		if err != nil {
			return fmt.Errorf("getting vnet: %w", err)
		}

	} else if err != nil {
		return fmt.Errorf("getting vnet: %w", err)
	}

	err = netlink.LinkSetUp(vnet)
	if err != nil {
		return fmt.Errorf("bringing vnet up: %w", err)
	}

	err = netlink.LinkSetUp(&netlink.GenericLink{
		LinkAttrs: netlink.LinkAttrs{
			Index: 1, // loopback interface
		},
	})
	if err != nil {
		return fmt.Errorf("bringing loopback up: %w", err)
	}

	for _, ipnet := range args.Addresses() {
		err = netlink.AddrReplace(vnet, &netlink.Addr{
			IPNet: ipnet,
		})
		if err != nil {
			return fmt.Errorf("configuring address on vnet: %w", err)
		}
	}

	err = netlink.RouteReplace(&netlink.Route{
		Family: netlink.FAMILY_V4,
		Dst: &net.IPNet{
			IP:   net.IPv4zero,
			Mask: net.CIDRMask(0, 32),
		},
		LinkIndex: vnet.Attrs().Index,
	})
	if err != nil {
		return fmt.Errorf("configuring IPv4 default route: %w", err)
	}

	err = netlink.RouteReplace(&netlink.Route{
		Family: netlink.FAMILY_V6,
		Dst: &net.IPNet{
			IP:   net.IPv6zero,
			Mask: net.CIDRMask(0, 128),
		},
		LinkIndex: vnet.Attrs().Index,
	})
	if err != nil {
		return fmt.Errorf("configuring IPv4 default route: %w", err)
	}

	return nil
}

func delete() error {
	netnsFile, err := os.Open(args.NetnsPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil // namespace does not exist, nothing to do
	}
	if err != nil {
		return fmt.Errorf("opening %s: %w", args.NetnsPath(), err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer netnsFile.Close()

	err = unix.Setns(int(netnsFile.Fd()), unix.CLONE_NEWNET)
	if err != nil {
		return fmt.Errorf("entering existing network namespace: %w", err)
	}

	vnet, err := netlink.LinkByName("vnet")
	if errIsLinkNotFound(err) {
		return nil // veth does not exist, nothing to be done
	}
	if err != nil {
		return fmt.Errorf("getting vnet: %w", err)
	}

	err = netlink.LinkDel(vnet)
	if err != nil {
		return fmt.Errorf("deleting vnet: %w", err)
	}

	err = unix.Unmount(args.NetnsPath(), unix.MNT_DETACH)
	if err != nil {
		return fmt.Errorf("unmounting network namespace: %w", err)
	}

	err = os.Remove(args.NetnsPath())
	if err != nil {
		return fmt.Errorf("deleting %s: %w", args.NetnsPath(), err)
	}

	return nil
}

func errIsLinkNotFound(err error) bool {
	var notFound netlink.LinkNotFoundError
	return errors.As(err, &notFound)
}
