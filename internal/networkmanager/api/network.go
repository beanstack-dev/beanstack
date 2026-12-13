package api

import (
	"beanstack/api/networkmanager"
	"beanstack/api/networkmanager/networkmanagerconnect"
	"beanstack/api/types"
	"beanstack/internal/networkmanager/bpf"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"

	"connectrpc.com/connect"
	"github.com/vishvananda/netlink"
)

type NetworkServiceOptions struct {
	Parent                   string
	DhcpClientExecutablePath string
	MetadataIpv4Address      net.IP
	MetadataIpv6Address      net.IP
}

type NetworkServiceServer struct {
	networkmanagerconnect.UnimplementedNetworkServiceHandler

	opts NetworkServiceOptions

	mu sync.Mutex

	ebpf bpf.Manager
}

func NewNetworkServiceServer(opts NetworkServiceOptions) *NetworkServiceServer {
	return &NetworkServiceServer{
		opts: opts,

		ebpf: bpf.Instance,
	}
}

func (n *NetworkServiceServer) ConfigureNetwork(
	ctx context.Context,
	request *connect.Request[networkmanager.ConfigureNetworkRequest],
) (*connect.Response[networkmanager.ConfigureNetworkResponse], error) {
	vlanID := int(request.Msg.GetVlanId())
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vlan_id", vlanID))

	n.mu.Lock()
	defer n.mu.Unlock()

	err := n.configureNetwork(ctx, request.Msg.GetTransport(), vlanID, request.Msg.GetNatEnabled(), request.Msg.GetSubnet())
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&networkmanager.ConfigureNetworkResponse{}), nil
}

func (n *NetworkServiceServer) RemoveNetwork(
	ctx context.Context,
	request *connect.Request[networkmanager.RemoveNetworkRequest],
) (*connect.Response[networkmanager.RemoveNetworkResponse], error) {
	vlanID := int(request.Msg.GetVlanId())
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vlan_id", vlanID))

	n.mu.Lock()
	defer n.mu.Unlock()

	err := n.removeNetwork(ctx, request.Msg.GetTransport(), vlanID)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&networkmanager.RemoveNetworkResponse{}), nil
}

func (n *NetworkServiceServer) ConfigureAdapter(ctx context.Context, request *connect.Request[networkmanager.ConfigureAdapterRequest]) (*connect.Response[networkmanager.ConfigureAdapterResponse], error) {
	vlanID := int(request.Msg.GetVlanId())
	adapterKey := request.Msg.GetAdapterKey()

	macAddr, err := net.ParseMAC(request.Msg.GetMacAddr())
	if err != nil {
		return nil, fmt.Errorf("invalid MAC address %q: %w", request.Msg.GetMacAddr(), err)
	}

	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vlan_id", vlanID, "adapter_key", adapterKey))

	n.mu.Lock()
	defer n.mu.Unlock()

	addresses, err := parseAddressSet(request.Msg.GetFixedAddresses(), request.Msg.GetFloatingAddresses())
	if err != nil {
		return nil, err
	}

	err = n.configureAdapter(ctx, request.Msg.GetTransport(), adapterKey, vlanID, macAddr, request.Msg.GetNatEnabled(), request.Msg.GetSubnet(), request.Msg.GetAdapterType(), request.Msg.GetIpamMode(), addresses)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&networkmanager.ConfigureAdapterResponse{}), nil
}

func (n *NetworkServiceServer) RemoveAdapter(ctx context.Context, request *connect.Request[networkmanager.RemoveAdapterRequest]) (*connect.Response[networkmanager.RemoveAdapterResponse], error) {
	vlanID := int(request.Msg.GetVlanId())
	adapterKey := request.Msg.GetAdapterKey()
	ctx = logging.WithLogger(ctx, logging.FromContext(ctx).With("vlan_id", vlanID, "adapter_key", adapterKey))

	n.mu.Lock()
	defer n.mu.Unlock()

	addresses, err := parseAddressSet(request.Msg.GetFixedAddresses(), request.Msg.GetFloatingAddresses())
	if err != nil {
		return nil, err
	}

	err = n.removeAdapter(ctx, adapterKey, vlanID, request.Msg.GetSubnet(), request.Msg.GetAdapterType(), addresses)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&networkmanager.RemoveAdapterResponse{}), nil
}

func (n *NetworkServiceServer) configureNetwork(ctx context.Context, transport networkmanager.SegmentTransport, segmentID int, natEnabled bool, subnet string) error {
	logging.FromContext(ctx).Infof("configuring %s segment %d", transport, segmentID)

	segment, err := n.configureSegment(transport, segmentID)
	if err != nil {
		return err
	}

	name, err := n.segmentName(transport, segmentID)
	if err != nil {
		return err
	}

	err = disableHostIpv6Autoconf(name)
	if err != nil {
		return err
	}

	err = netlink.LinkSetUp(segment)
	if err != nil {
		return fmt.Errorf("bringing up segment %d: %w", segmentID, err)
	}

	if natEnabled {
		err = n.configureNat(ctx, segmentID, segment.Attrs().Index, subnet)
		if err != nil {
			return fmt.Errorf("configuring nat: %w", err)
		}
	}

	return nil
}

func (n *NetworkServiceServer) segmentName(transport networkmanager.SegmentTransport, segmentID int) (string, error) {
	switch transport {
	case networkmanager.SegmentTransport_SEGMENT_TRANSPORT_VLAN:
		return n.vlanName(segmentID), nil

	case networkmanager.SegmentTransport_SEGMENT_TRANSPORT_LOCAL:
		return fmt.Sprintf("bslo%d", segmentID), nil

	default:
		return "", fmt.Errorf("unknown segment transport: %s", transport)
	}
}

func (n *NetworkServiceServer) configureSegment(transport networkmanager.SegmentTransport, segmentID int) (netlink.Link, error) {
	switch transport {
	case networkmanager.SegmentTransport_SEGMENT_TRANSPORT_VLAN:
		return n.configureVlan(segmentID)

	case networkmanager.SegmentTransport_SEGMENT_TRANSPORT_LOCAL:
		return n.configureLocalSegment(segmentID)

	default:
		return nil, fmt.Errorf("unknown segment transport: %s", transport)
	}
}

func (n *NetworkServiceServer) configureLocalSegment(segmentID int) (netlink.Link, error) {
	name, err := n.segmentName(networkmanager.SegmentTransport_SEGMENT_TRANSPORT_LOCAL, segmentID)
	if err != nil {
		return nil, err
	}

	link, err := netlink.LinkByName(name)
	if err == nil {
		return link, nil
	}

	if !errIsLinkNotFound(err) {
		return nil, fmt.Errorf("getting local segment %q: %w", name, err)
	}

	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = name

	dummy := &netlink.Dummy{LinkAttrs: linkAttrs}

	err = netlink.LinkAdd(dummy)
	if err != nil {
		return nil, fmt.Errorf("creating local segment %q: %w", name, err)
	}

	return dummy, nil
}

func ensureParentInterface(name string) error {
	_, err := netlink.LinkByName(name)
	if err != nil {
		if !errIsLinkNotFound(err) {
			return fmt.Errorf("getting parent interface %q: %w", name, err)
		}

		linkAttrs := netlink.NewLinkAttrs()
		linkAttrs.Name = name

		dummy := &netlink.Dummy{LinkAttrs: linkAttrs}

		err = netlink.LinkAdd(dummy)
		if err != nil {
			return fmt.Errorf("creating parent interface %q: %w", name, err)
		}

		return netlink.LinkSetUp(dummy)
	}

	return nil
}

func (n *NetworkServiceServer) configureVlan(vlanID int) (netlink.Link, error) {
	parent, err := netlink.LinkByName(n.opts.Parent)
	if err != nil {
		return nil, fmt.Errorf("getting parent interface %q: %w", n.opts.Parent, err)
	}

	name := n.vlanName(vlanID)

	vlan, err := netlink.LinkByName(name)
	if err == nil {
		return vlan, nil
	}

	if !errIsLinkNotFound(err) {
		return nil, fmt.Errorf("getting vlan %q: %w", name, err)
	}

	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = name
	linkAttrs.ParentIndex = parent.Attrs().Index

	vlan = &netlink.Vlan{
		LinkAttrs:    linkAttrs,
		VlanId:       vlanID,
		VlanProtocol: netlink.VLAN_PROTOCOL_8021Q,
	}

	err = netlink.LinkAdd(vlan)
	if err != nil {
		return nil, fmt.Errorf("creating vlan %q: %w", name, err)
	}

	return vlan, nil
}

func (n *NetworkServiceServer) removeNetwork(ctx context.Context, transport networkmanager.SegmentTransport, segmentID int) error {
	err := n.removeNat(ctx, segmentID)
	if err != nil {
		return fmt.Errorf("removing nat: %w", err)
	}

	name, err := n.segmentName(transport, segmentID)
	if err != nil {
		return err
	}

	err = n.removeLink(name)
	if err != nil {
		return fmt.Errorf("removing segment: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) removeLink(name string) error {
	link, err := netlink.LinkByName(name)
	if errIsLinkNotFound(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("getting link %s: %w", name, err)
	}

	err = netlink.LinkDel(link)
	if err != nil {
		return fmt.Errorf("deleting link %s: %w", name, err)
	}

	return nil
}

func (n *NetworkServiceServer) vlanName(vlanID int) string {
	return fmt.Sprintf("%s.%d", n.opts.Parent, vlanID)
}

func (n *NetworkServiceServer) configureMacvtap(name string, macAddr net.HardwareAddr, parentIndex int) (netlink.Link, error) {
	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = name
	linkAttrs.ParentIndex = parentIndex
	linkAttrs.HardwareAddr = macAddr

	tapLink := &netlink.Macvtap{
		Macvlan: netlink.Macvlan{
			LinkAttrs: linkAttrs,
			Mode:      netlink.MACVLAN_MODE_BRIDGE,
		},
	}

	tap, err := netlink.LinkByName(name)

	var notFound netlink.LinkNotFoundError
	if errors.As(err, &notFound) {
		err := netlink.LinkAdd(tapLink)
		if err != nil {
			return nil, fmt.Errorf("creating macvtap %q: %w", name, err)
		}

		tap = tapLink
	} else if err != nil {
		return nil, fmt.Errorf("getting tap: %w", err)
	} else if tap.Attrs().ParentIndex != parentIndex {
		err = netlink.LinkDel(tap)
		if err != nil {
			return nil, fmt.Errorf("removing macvtap %q with a stale parent: %w", name, err)
		}

		err = netlink.LinkAdd(tapLink)
		if err != nil {
			return nil, fmt.Errorf("recreating macvtap %q: %w", name, err)
		}

		tap = tapLink
	} else if !bytes.Equal(tap.Attrs().HardwareAddr, macAddr) {
		tapLink.Index = tap.Attrs().Index

		err := netlink.LinkModify(tapLink)
		if err != nil {
			return nil, fmt.Errorf("updating macvtap %q: %w", name, err)
		}

		tap = tapLink
	}

	err = disableHostIpv6Autoconf(name)
	if err != nil {
		return nil, err
	}

	return tap, nil
}

func disableHostIpv6Autoconf(name string) error {
	err := os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/addr_gen_mode", name), []byte("1"), 0o644)
	if err != nil {
		return fmt.Errorf("configuring address generation mode on %s: %w", name, err)
	}

	err = os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/accept_ra", name), []byte("0"), 0o644)
	if err != nil {
		return fmt.Errorf("disabling router advertisement acceptance on %s: %w", name, err)
	}

	return nil
}

func (n *NetworkServiceServer) configureMacvlan(name string, macAddr net.HardwareAddr, parentIndex int) (netlink.Link, error) {
	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = name
	linkAttrs.ParentIndex = parentIndex
	linkAttrs.HardwareAddr = macAddr

	macvlanLink := &netlink.Macvlan{
		LinkAttrs: linkAttrs,
		Mode:      netlink.MACVLAN_MODE_BRIDGE,
	}

	link, err := netlink.LinkByName(name)

	var notFound netlink.LinkNotFoundError
	if errors.As(err, &notFound) {
		err := netlink.LinkAdd(macvlanLink)
		if err != nil {
			return nil, fmt.Errorf("creating macvlan %q: %w", name, err)
		}

		link = macvlanLink
	} else if err != nil {
		return nil, fmt.Errorf("getting macvlan: %w", err)
	} else if link.Attrs().ParentIndex != parentIndex {
		err = netlink.LinkDel(link)
		if err != nil {
			return nil, fmt.Errorf("removing macvlan %q with a stale parent: %w", name, err)
		}

		err = netlink.LinkAdd(macvlanLink)
		if err != nil {
			return nil, fmt.Errorf("recreating macvlan %q: %w", name, err)
		}

		link = macvlanLink
	} else if !bytes.Equal(link.Attrs().HardwareAddr, macAddr) {
		macvlanLink.Index = link.Attrs().Index

		err := netlink.LinkModify(macvlanLink)
		if err != nil {
			return nil, fmt.Errorf("updating macvlan %q: %w", name, err)
		}

		link = macvlanLink
	}

	err = disableHostIpv6Autoconf(name)
	if err != nil {
		return nil, err
	}

	return link, nil
}

func (n *NetworkServiceServer) configureVethPair(adapterKey string, macAddr net.HardwareAddr) (netlink.Link, error) {
	hostName := netdev.VethHostName(adapterKey)

	host, err := netlink.LinkByName(hostName)
	if err == nil {
		return host, nil
	}

	if !errIsLinkNotFound(err) {
		return nil, fmt.Errorf("getting veth host end %q: %w", hostName, err)
	}

	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = hostName

	err = netlink.LinkAdd(&netlink.Veth{
		LinkAttrs:        linkAttrs,
		PeerName:         netdev.VethInstanceName(adapterKey),
		PeerHardwareAddr: macAddr,
	})
	if err != nil {
		return nil, fmt.Errorf("creating veth pair %q: %w", hostName, err)
	}

	host, err = netlink.LinkByName(hostName)
	if err != nil {
		return nil, fmt.Errorf("getting veth host end %q: %w", hostName, err)
	}

	return host, nil
}

type addressSet struct {
	fixed    []netip.Addr
	floating []netip.Addr
}

func (s addressSet) all() []netip.Addr {
	all := make([]netip.Addr, 0, len(s.fixed)+len(s.floating))
	all = append(all, s.fixed...)
	all = append(all, s.floating...)

	return all
}

func parseAddressSet(fixed []string, floating []string) (addressSet, error) {
	set := addressSet{}

	parsedFixed, err := parseAddresses(fixed)
	if err != nil {
		return set, err
	}

	parsedFloating, err := parseAddresses(floating)
	if err != nil {
		return set, err
	}

	set.fixed = parsedFixed
	set.floating = parsedFloating

	return set, nil
}

func parseAddresses(addresses []string) ([]netip.Addr, error) {
	parsed := make([]netip.Addr, 0, len(addresses))
	for _, address := range addresses {
		prefix, err := netip.ParsePrefix(address)
		if err != nil {
			return nil, fmt.Errorf("parsing address %q: %w", address, err)
		}

		parsed = append(parsed, prefix.Addr())
	}

	return parsed, nil
}

func (n *NetworkServiceServer) configureAdapter(_ context.Context, transport networkmanager.SegmentTransport, adapterKey string, vlanID int, macAddr net.HardwareAddr, natEnabled bool, subnet string, adapterType networkmanager.AdapterType, ipamMode types.IpamMode, addresses addressSet) error {
	managed := ipamMode != types.IpamMode_IPAM_MODE_UNMANAGED

	segmentName, err := n.segmentName(transport, vlanID)
	if err != nil {
		return err
	}

	vlan, err := netlink.LinkByName(segmentName)
	if err != nil {
		return fmt.Errorf("getting segment device: %w", err)
	}

	name := netdev.NicName(adapterKey)

	var nic netlink.Link

	switch adapterType {
	case networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN:
		nic, err = n.configureMacvlan(name, macAddr, vlan.Attrs().Index)
	case networkmanager.AdapterType_ADAPTER_TYPE_MACVTAP:
		nic, err = n.configureMacvtap(name, macAddr, vlan.Attrs().Index)
	default:
		return fmt.Errorf("unknown adapter type: %s", adapterType)
	}

	if err != nil {
		return fmt.Errorf("configuring adapter: %w", err)
	}

	err = netlink.LinkSetUp(nic)
	if err != nil {
		return fmt.Errorf("bringing %s up: %w", name, err)
	}

	nicIndex := nic.Attrs().Index
	ingressIndex := nicIndex

	if adapterType == networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN {
		host, err := n.configureVethPair(adapterKey, macAddr)
		if err != nil {
			return fmt.Errorf("configuring veth pair for %s: %w", name, err)
		}

		err = netlink.LinkSetUp(host)
		if err != nil {
			return fmt.Errorf("bringing %s up: %w", host.Attrs().Name, err)
		}

		ingressIndex = host.Attrs().Index

		instanceName := netdev.VethInstanceName(adapterKey)

		instance, err := netlink.LinkByName(instanceName)
		if err != nil && !errIsLinkNotFound(err) {
			return fmt.Errorf("getting %s: %w", instanceName, err)
		}

		if err == nil {
			err = n.ebpf.AttachXdpPass(instance.Attrs().Index)
			if err != nil {
				return fmt.Errorf("attaching xdp pass to %s: %w", instanceName, err)
			}
		}

		err = n.ebpf.AttachRelay(nicIndex)
		if err != nil {
			return fmt.Errorf("attaching relay to %s: %w", name, err)
		}

		err = n.ebpf.AttachRelay(ingressIndex)
		if err != nil {
			return fmt.Errorf("attaching relay to %s: %w", host.Attrs().Name, err)
		}

		err = n.ebpf.LinkRelay(nicIndex, ingressIndex)
		if err != nil {
			return fmt.Errorf("linking %s to %s: %w", name, host.Attrs().Name, err)
		}
	}

	// a container's own traffic arrives on the veth host end, a vm's leaves
	// through its macvtap, so the guards have to follow the instance rather
	// than the device.
	guardIndex, guardEgress := ingressIndex, false
	if adapterType != networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN {
		guardIndex, guardEgress = nicIndex, true
	}

	if managed {
		err = n.ebpf.AttachDhcpGuard(guardIndex, macAddr, guardEgress)
		if err != nil {
			return fmt.Errorf("attaching dhcp guard for %s: %w", name, err)
		}
	}

	if managed {
		err = n.ebpf.SetAllowedSourceAddresses(guardIndex, addresses.all())
		if err != nil {
			return fmt.Errorf("setting allowed source addresses for %s: %w", name, err)
		}

		err = n.ebpf.AttachSourceGuard(guardIndex, guardEgress)
		if err != nil {
			return fmt.Errorf("attaching source guard for %s: %w", name, err)
		}
	} else {
		err = n.ebpf.RemoveSourceGuard(guardIndex)
		if err != nil {
			return fmt.Errorf("removing source guard for %s: %w", name, err)
		}
	}

	if managed || natEnabled {
		if adapterType == networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN {
			err = n.ebpf.AttachArpResponder(ingressIndex)
		} else {
			err = n.ebpf.AttachArpResponderEgress(nicIndex)
		}

		if err != nil {
			return fmt.Errorf("attaching arp responder for %s: %w", name, err)
		}

		if adapterType == networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN {
			err = n.ebpf.AttachNdpResponder(ingressIndex)
		} else {
			err = n.ebpf.AttachNdpResponderEgress(nicIndex)
		}

		if err != nil {
			return fmt.Errorf("attaching ndp responder for %s: %w", name, err)
		}
	}

	if managed {
		err = n.ebpf.AttachDhcpRelay(nicIndex)
		if err != nil {
			return fmt.Errorf("attaching dhcp relay on %s: %w", name, err)
		}

		err = n.configureRaSource(nicIndex, vlanID, subnet, adapterType)
		if err != nil {
			return fmt.Errorf("configuring router advertisement source on %s: %w", name, err)
		}

		err = n.ebpf.SetMetadataArpResponse(ingressIndex)
		if err != nil {
			return fmt.Errorf("setting metadata arp response for %s: %w", name, err)
		}

		err = n.ebpf.SetMetadataNdpResponse(ingressIndex)
		if err != nil {
			return fmt.Errorf("setting metadata ndp response for %s: %w", name, err)
		}

		err = n.ebpf.AttachMetadataRedirect(nicIndex)
		if err != nil {
			return fmt.Errorf("attaching metadata redirect on %s: %w", name, err)
		}
	}

	if natEnabled {
		err = n.configureGatewayRedirect(nicIndex, ingressIndex, vlanID, subnet)
		if err != nil {
			return fmt.Errorf("configuring gateway redirect on %s: %w", name, err)
		}

		err = n.configureGatewayNeighbours(vlanID, macAddr, addresses.all())
		if err != nil {
			return fmt.Errorf("configuring gateway neighbours for %s: %w", name, err)
		}
	}

	return nil
}

func (n *NetworkServiceServer) configureRaSource(nicIndex int, vlanID int, subnet string, adapterType networkmanager.AdapterType) error {
	advertised := false

	if adapterType != networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN && subnet != "" {
		prefix, err := netip.ParsePrefix(subnet)
		if err != nil {
			return fmt.Errorf("parsing subnet %q: %w", subnet, err)
		}

		advertised = prefix.Addr().Is6()
	}

	if !advertised {
		return n.ebpf.RemoveRaSource(nicIndex)
	}

	return n.ebpf.SetRaSource(nicIndex, netdev.GatewayLinkLocalAddress(vlanID))
}

func linkIndex(name string) (int, error) {
	link, err := netlink.LinkByName(name)
	if errIsLinkNotFound(err) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("getting link %s: %w", name, err)
	}

	return link.Attrs().Index, nil
}

func (n *NetworkServiceServer) removeAdapter(_ context.Context, adapterKey string, vlanID int, subnet string, adapterType networkmanager.AdapterType, addresses addressSet) error {
	nicName := netdev.NicName(adapterKey)
	hostName := netdev.VethHostName(adapterKey)

	nicIndex, err := linkIndex(nicName)
	if err != nil {
		return err
	}

	ingressIndex := nicIndex

	if adapterType == networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN {
		hostIndex, err := linkIndex(hostName)
		if err != nil {
			return err
		}

		if hostIndex != 0 {
			ingressIndex = hostIndex
		}

		if nicIndex != 0 && hostIndex != 0 {
			err = n.ebpf.UnlinkRelay(nicIndex, hostIndex)
			if err != nil {
				return fmt.Errorf("unlinking relay for %s: %w", nicName, err)
			}
		}

		for _, iface := range []int{nicIndex, hostIndex} {
			if iface == 0 {
				continue
			}

			err = n.ebpf.RemoveRelay(iface)
			if err != nil {
				return fmt.Errorf("removing relay from interface %d: %w", iface, err)
			}
		}
	}

	guardIndex := ingressIndex
	if adapterType != networkmanager.AdapterType_ADAPTER_TYPE_MACVLAN {
		guardIndex = nicIndex
	}

	if guardIndex != 0 {
		err = n.ebpf.RemoveDhcpGuard(guardIndex)
		if err != nil {
			return fmt.Errorf("removing dhcp guard from interface %d: %w", guardIndex, err)
		}

		err = n.ebpf.RemoveSourceGuard(guardIndex)
		if err != nil {
			return fmt.Errorf("removing source guard from interface %d: %w", guardIndex, err)
		}
	}

	if ingressIndex != 0 {
		err = n.ebpf.RemoveMetadataArpResponse(ingressIndex)
		if err != nil {
			return fmt.Errorf("removing metadata arp response from interface %d: %w", ingressIndex, err)
		}

		err = n.ebpf.RemoveMetadataNdpResponse(ingressIndex)
		if err != nil {
			return fmt.Errorf("removing metadata ndp response from interface %d: %w", ingressIndex, err)
		}

		err = n.ebpf.RemoveArpResponder(ingressIndex)
		if err != nil {
			return fmt.Errorf("removing arp responder from interface %d: %w", ingressIndex, err)
		}

		err = n.ebpf.RemoveNdpResponder(ingressIndex)
		if err != nil {
			return fmt.Errorf("removing ndp responder from interface %d: %w", ingressIndex, err)
		}
	}

	if nicIndex != 0 {
		err = n.ebpf.RemoveArpResponderEgress(nicIndex)
		if err != nil {
			return fmt.Errorf("removing egress arp responder from %s: %w", nicName, err)
		}

		err = n.ebpf.RemoveNdpResponderEgress(nicIndex)
		if err != nil {
			return fmt.Errorf("removing egress ndp responder from %s: %w", nicName, err)
		}

		err = n.ebpf.RemoveDhcpRelay(nicIndex)
		if err != nil {
			return fmt.Errorf("removing dhcp relay from %s: %w", nicName, err)
		}

		err = n.ebpf.RemoveRaSource(nicIndex)
		if err != nil {
			return fmt.Errorf("removing router advertisement source from %s: %w", nicName, err)
		}

		err = n.ebpf.RemoveMetadataRedirect(nicIndex)
		if err != nil {
			return fmt.Errorf("removing metadata redirect from %s: %w", nicName, err)
		}
	}

	err = n.removeGatewayRedirect(nicIndex, ingressIndex, vlanID, subnet)
	if err != nil {
		return fmt.Errorf("removing gateway redirect for %s: %w", nicName, err)
	}

	err = n.removeGatewayNeighbours(vlanID, addresses.all())
	if err != nil {
		return fmt.Errorf("removing gateway neighbours for %s: %w", nicName, err)
	}

	err = n.removeLink(hostName)
	if err != nil {
		return fmt.Errorf("removing veth host end: %w", err)
	}

	err = n.removeLink(nicName)
	if err != nil {
		return fmt.Errorf("removing adapter: %w", err)
	}

	return nil
}

func errIsLinkNotFound(err error) bool {
	var notFound netlink.LinkNotFoundError
	return errors.As(err, &notFound)
}
