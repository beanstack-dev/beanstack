package api

import (
	"beanstack/api/networkmanager"
	"beanstack/api/types"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"context"
	"fmt"
	"net"
	"net/netip"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"
)

func (n *NetworkServiceServer) AttachInstanceAdapters(
	ctx context.Context,
	request *connect.Request[networkmanager.AttachInstanceAdaptersRequest],
) (*connect.Response[networkmanager.AttachInstanceAdaptersResponse], error) {
	instanceID, err := uuid.Parse(request.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid instance id %q: %w", request.Msg.GetInstanceId(), err)
	}

	pid := int(request.Msg.GetPid())
	if pid <= 0 {
		return nil, fmt.Errorf("invalid pid %d", pid)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("instance_id", instanceID, "pid", pid))

	n.mu.Lock()
	defer n.mu.Unlock()

	instanceNs, err := netns.GetFromPid(pid)
	if err != nil {
		return nil, fmt.Errorf("getting network namespace of pid %d: %w", pid, err)
	}
	defer logging.CloseAndLog(ctx, &instanceNs, "instance network namespace handle")

	handle, err := netlink.NewHandleAt(instanceNs)
	if err != nil {
		return nil, fmt.Errorf("opening netlink handle in instance namespace: %w", err)
	}
	defer handle.Close()

	for _, adapter := range request.Msg.GetAdapters() {
		err = n.attachInstanceAdapter(ctx, instanceNs, handle, adapter)
		if err != nil {
			return nil, err
		}
	}

	err = n.ensureDhcpClient(ctx, instanceID, pid, dhcpInterfaceNames(request.Msg.GetAdapters()))
	if err != nil {
		return nil, fmt.Errorf("ensuring dhcp client: %w", err)
	}

	return connect.NewResponse(&networkmanager.AttachInstanceAdaptersResponse{}), nil
}

func (n *NetworkServiceServer) attachInstanceAdapter(
	ctx context.Context,
	instanceNs netns.NsHandle,
	handle *netlink.Handle,
	adapter *networkmanager.InstanceAdapter,
) error {
	logger := logging.FromContext(ctx)

	adapterName := netdev.VethInstanceName(adapter.GetAdapterKey())
	interfaceName := adapter.GetInterfaceName()

	link, err := handle.LinkByName(interfaceName)
	if err != nil && !errIsLinkNotFound(err) {
		return fmt.Errorf("looking for %s in instance namespace: %w", interfaceName, err)
	}

	if err != nil {
		rootLink, err := netlink.LinkByName(adapterName)
		if err != nil {
			return fmt.Errorf("finding adapter %s: %w", adapterName, err)
		}

		err = netlink.LinkSetNsFd(rootLink, int(instanceNs))
		if err != nil {
			return fmt.Errorf("moving adapter %s into instance namespace: %w", adapterName, err)
		}

		moved, err := handle.LinkByName(adapterName)
		if err != nil {
			return fmt.Errorf("finding adapter %s in instance namespace: %w", adapterName, err)
		}

		err = handle.LinkSetName(moved, interfaceName)
		if err != nil {
			return fmt.Errorf("renaming adapter %s to %s in instance namespace: %w", adapterName, interfaceName, err)
		}

		link, err = handle.LinkByName(interfaceName)
		if err != nil {
			return fmt.Errorf("finding adapter %s in instance namespace: %w", interfaceName, err)
		}

		logger.Infof("attached %s to instance as %s", adapterName, interfaceName)
	}

	err = handle.LinkSetUp(link)
	if err != nil {
		return fmt.Errorf("bringing up %s in instance namespace: %w", interfaceName, err)
	}

	err = n.setInstanceAddresses(ctx, handle, link, adapter)
	if err != nil {
		return err
	}

	return n.setInstanceRoutes(ctx, handle, link, adapter)
}

func (n *NetworkServiceServer) setInstanceRoutes(
	ctx context.Context,
	handle *netlink.Handle,
	link netlink.Link,
	adapter *networkmanager.InstanceAdapter,
) error {
	logger := logging.FromContext(ctx)

	if adapter.GetIpamMode() == types.IpamMode_IPAM_MODE_UNMANAGED {
		return nil
	}

	if adapter.GetSubnet() == "" {
		return nil
	}

	err := handle.RouteReplace(&netlink.Route{
		LinkIndex: link.Attrs().Index,
		Dst:       &net.IPNet{IP: n.opts.MetadataIpv4Address, Mask: net.CIDRMask(32, 32)},
		Scope:     netlink.SCOPE_LINK,
	})
	if err != nil {
		return fmt.Errorf("routing %s on-link on %s: %w", n.opts.MetadataIpv4Address, adapter.GetInterfaceName(), err)
	}

	logger.Infof("routed %s on-link on %s", n.opts.MetadataIpv4Address, adapter.GetInterfaceName())

	err = handle.RouteReplace(&netlink.Route{
		LinkIndex: link.Attrs().Index,
		Dst:       &net.IPNet{IP: n.opts.MetadataIpv6Address, Mask: net.CIDRMask(128, 128)},
	})
	if err != nil {
		return fmt.Errorf("routing %s on-link on %s: %w", n.opts.MetadataIpv6Address, adapter.GetInterfaceName(), err)
	}

	logger.Infof("routed %s on-link on %s", n.opts.MetadataIpv6Address, adapter.GetInterfaceName())

	if !adapter.GetNatEnabled() {
		return nil
	}

	prefix, err := netip.ParsePrefix(adapter.GetSubnet())
	if err != nil {
		return fmt.Errorf("parsing subnet %q: %w", adapter.GetSubnet(), err)
	}

	gateway := net.IP(prefix.Masked().Addr().Next().AsSlice())

	err = handle.RouteReplace(&netlink.Route{
		LinkIndex: link.Attrs().Index,
		Gw:        gateway,
	})
	if err != nil {
		return fmt.Errorf("routing %s through %s: %w", adapter.GetInterfaceName(), gateway, err)
	}

	logger.Infof("routed %s through %s", adapter.GetInterfaceName(), gateway)

	return nil
}

func (n *NetworkServiceServer) setInstanceAddresses(
	ctx context.Context,
	handle *netlink.Handle,
	link netlink.Link,
	adapter *networkmanager.InstanceAdapter,
) error {
	logger := logging.FromContext(ctx)

	if adapter.GetIpamMode() == types.IpamMode_IPAM_MODE_UNMANAGED {
		return nil
	}

	addresses := make([]string, 0, len(adapter.GetFixedAddresses())+len(adapter.GetFloatingAddresses()))
	addresses = append(addresses, adapter.GetFixedAddresses()...)
	addresses = append(addresses, adapter.GetFloatingAddresses()...)

	wanted := make([]*net.IPNet, 0, len(addresses))
	for _, address := range addresses {
		ip, subnet, err := net.ParseCIDR(address)
		if err != nil {
			return fmt.Errorf("parsing address %q: %w", address, err)
		}

		wanted = append(wanted, &net.IPNet{IP: ip, Mask: subnet.Mask})
	}

	existing, err := handle.AddrList(link, netlink.FAMILY_ALL)
	if err != nil {
		return fmt.Errorf("listing addresses on %s: %w", adapter.GetInterfaceName(), err)
	}

	for _, addr := range existing {
		if isIpv6LinkLocal(addr.IPNet) {
			continue
		}

		if containsAddress(wanted, addr.IPNet) {
			continue
		}

		err = handle.AddrDel(link, &addr)
		if err != nil {
			return fmt.Errorf("removing %s from %s: %w", addr.IPNet, adapter.GetInterfaceName(), err)
		}

		logger.Infof("removed %s from %s", addr.IPNet, adapter.GetInterfaceName())
	}

	for _, address := range wanted {
		err = handle.AddrReplace(link, &netlink.Addr{IPNet: address})
		if err != nil {
			return fmt.Errorf("adding %s to %s: %w", address, adapter.GetInterfaceName(), err)
		}

		logger.Infof("configured %s on %s", address, adapter.GetInterfaceName())
	}

	return nil
}

func isIpv6LinkLocal(address *net.IPNet) bool {
	if address.IP.To4() != nil {
		return false
	}

	return address.IP.IsLinkLocalUnicast()
}

func containsAddress(addresses []*net.IPNet, address *net.IPNet) bool {
	for _, candidate := range addresses {
		if candidate.IP.Equal(address.IP) && candidate.Mask.String() == address.Mask.String() {
			return true
		}
	}

	return false
}

func dhcpInterfaceNames(adapters []*networkmanager.InstanceAdapter) []string {
	names := make([]string, 0, len(adapters))
	for _, adapter := range adapters {
		if adapter.GetIpamMode() != types.IpamMode_IPAM_MODE_UNMANAGED {
			continue
		}

		names = append(names, adapter.GetInterfaceName())
	}

	return names
}

func (n *NetworkServiceServer) DetachInstanceAdapters(
	ctx context.Context,
	request *connect.Request[networkmanager.DetachInstanceAdaptersRequest],
) (*connect.Response[networkmanager.DetachInstanceAdaptersResponse], error) {
	instanceID, err := uuid.Parse(request.Msg.GetInstanceId())
	if err != nil {
		return nil, fmt.Errorf("invalid instance id %q: %w", request.Msg.GetInstanceId(), err)
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	err = n.stopDhcpClient(ctx, instanceID)
	if err != nil {
		return nil, fmt.Errorf("stopping dhcp client: %w", err)
	}

	return connect.NewResponse(&networkmanager.DetachInstanceAdaptersResponse{}), nil
}
