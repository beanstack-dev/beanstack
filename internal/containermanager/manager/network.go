package manager

import (
	"beanstack/internal/shared/netdev"
	"fmt"

	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
)

func attachNetworkAdapter(pid int, adapterName string) error {
	link, err := netlink.LinkByName(adapterName)
	if err != nil {
		return fmt.Errorf("finding adapter %s: %w", adapterName, err)
	}

	containerNs, err := netns.GetFromPid(pid)
	if err != nil {
		return fmt.Errorf("getting network namespace of pid %d: %w", pid, err)
	}
	//goland:noinspection GoUnhandledErrorResult
	defer containerNs.Close()

	err = netlink.LinkSetNsFd(link, int(containerNs))
	if err != nil {
		return fmt.Errorf("moving adapter %s into container namespace: %w", adapterName, err)
	}

	handle, err := netlink.NewHandleAt(containerNs)
	if err != nil {
		return fmt.Errorf("opening netlink handle in container namespace: %w", err)
	}
	defer handle.Close()

	movedLink, err := handle.LinkByName(adapterName)
	if err != nil {
		return fmt.Errorf("finding adapter %s in container namespace: %w", adapterName, err)
	}

	err = handle.LinkSetName(movedLink, netdev.InstanceInterfaceName)
	if err != nil {
		return fmt.Errorf("renaming adapter %s to %s in container namespace: %w", adapterName, netdev.InstanceInterfaceName, err)
	}

	renamedLink, err := handle.LinkByName(netdev.InstanceInterfaceName)
	if err != nil {
		return fmt.Errorf("finding adapter %s in container namespace: %w", netdev.InstanceInterfaceName, err)
	}

	err = handle.LinkSetUp(renamedLink)
	if err != nil {
		return fmt.Errorf("bringing up adapter %s in container namespace: %w", netdev.InstanceInterfaceName, err)
	}

	return nil
}
