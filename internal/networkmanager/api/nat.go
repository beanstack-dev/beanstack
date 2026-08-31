package api

import (
	"beanstack/internal/shared/logging"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"

	"github.com/google/nftables"
	"github.com/google/nftables/expr"
	"github.com/vishvananda/netlink"
)

const natTableName = "beanstack"

func natChainName(vlanId int) string {
	return fmt.Sprintf("bsnat%d", vlanId)
}

func gatewayAdapterName(vlanId int) string {
	return fmt.Sprintf("bsgw%d", vlanId)
}

func gatewayMacAddress(vlanId int) net.HardwareAddr {
	return net.HardwareAddr{0x02, 0xbe, 0xef, 0x00, byte(vlanId >> 8), byte(vlanId)}
}

func gatewayLinkLocalAddress(vlanId int) net.IP {
	mac := gatewayMacAddress(vlanId)

	return net.IP{
		0xfe, 0x80, 0, 0, 0, 0, 0, 0,
		mac[0] ^ 0x02, mac[1], mac[2], 0xff, 0xfe, mac[3], mac[4], mac[5],
	}
}

func parseGatewaySubnet(subnet string) (netip.Prefix, netip.Addr, error) {
	prefix, err := netip.ParsePrefix(subnet)
	if err != nil {
		return netip.Prefix{}, netip.Addr{}, fmt.Errorf("parsing subnet %q: %w", subnet, err)
	}

	prefix = prefix.Masked()
	return prefix, prefix.Addr().Next(), nil
}

func (n *NetworkServiceServer) configureNat(ctx context.Context, vlanId int, vlanIndex int, subnet string) error {
	logger := logging.FromContext(ctx)

	prefix, gatewayAddr, err := parseGatewaySubnet(subnet)
	if err != nil {
		return err
	}

	logger.Infof("configuring nat gateway adapter for vlan %d with address %s/%d", vlanId, gatewayAddr, prefix.Bits())

	gateway, err := n.configureMacvlan(gatewayAdapterName(vlanId), gatewayMacAddress(vlanId), vlanIndex)
	if err != nil {
		return fmt.Errorf("configuring gateway adapter: %w", err)
	}

	err = netlink.LinkSetARPOff(gateway)
	if err != nil {
		return fmt.Errorf("disabling arp on gateway adapter: %w", err)
	}

	err = netlink.LinkSetUp(gateway)
	if err != nil {
		return fmt.Errorf("bringing up gateway adapter: %w", err)
	}

	addr := &netlink.Addr{IPNet: &net.IPNet{
		IP:   gatewayAddr.AsSlice(),
		Mask: net.CIDRMask(prefix.Bits(), gatewayAddr.BitLen()),
	}}
	err = netlink.AddrAdd(gateway, addr)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("assigning gateway address: %w", err)
	}

	if gatewayAddr.Is6() {
		linkLocal := &netlink.Addr{IPNet: &net.IPNet{
			IP:   gatewayLinkLocalAddress(vlanId),
			Mask: net.CIDRMask(64, 128),
		}}

		err = netlink.AddrAdd(gateway, linkLocal)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("assigning gateway link local address: %w", err)
		}

		logger.Infof("gateway for vlan %d holds link local %s", vlanId, linkLocal.IP)
	}

	if gatewayAddr.Is6() {
		err = n.ensureAdvertiser(vlanId, prefix)
		if err != nil {
			return fmt.Errorf("ensuring router advertiser: %w", err)
		}
	}

	err = enableForwarding(prefix.Addr())
	if err != nil {
		return fmt.Errorf("enabling ip forwarding: %w", err)
	}

	err = n.ensureMasqueradeRule(vlanId, prefix)
	if err != nil {
		return fmt.Errorf("configuring masquerade rule: %w", err)
	}

	return nil
}

func enableForwarding(addr netip.Addr) error {
	path := "/proc/sys/net/ipv4/ip_forward"
	if addr.Is6() {
		path = "/proc/sys/net/ipv6/conf/all/forwarding"
	}

	return os.WriteFile(path, []byte("1"), 0o644)
}

func natFamily(addr netip.Addr) nftables.TableFamily {
	if addr.Is6() {
		return nftables.TableFamilyIPv6
	}

	return nftables.TableFamilyIPv4
}

func (n *NetworkServiceServer) ensureMasqueradeRule(vlanId int, subnet netip.Prefix) error {
	conn, err := nftables.New()
	if err != nil {
		return fmt.Errorf("connecting to nftables: %w", err)
	}

	table := &nftables.Table{Name: natTableName, Family: natFamily(subnet.Addr())}

	chainName := natChainName(vlanId)
	_, err = conn.ListChain(table, chainName)
	if err == nil {
		return nil
	}

	conn.AddTable(table)

	acceptPolicy := nftables.ChainPolicyAccept
	chain := conn.AddChain(&nftables.Chain{
		Name:     chainName,
		Table:    table,
		Type:     nftables.ChainTypeNAT,
		Hooknum:  nftables.ChainHookPostrouting,
		Priority: nftables.ChainPriorityNATSource,
		Policy:   &acceptPolicy,
	})

	addrLen := uint32(4)
	offset := uint32(12)
	if subnet.Addr().Is6() {
		addrLen = 16
		offset = 8
	}

	conn.AddRule(&nftables.Rule{
		Table: table,
		Chain: chain,
		Exprs: []expr.Any{
			&expr.Payload{
				DestRegister: 1,
				Base:         expr.PayloadBaseNetworkHeader,
				Offset:       offset,
				Len:          addrLen,
			},
			&expr.Bitwise{
				SourceRegister: 1,
				DestRegister:   1,
				Len:            addrLen,
				Mask:           net.CIDRMask(subnet.Bits(), int(addrLen)*8),
				Xor:            make([]byte, addrLen),
			},
			&expr.Cmp{
				Op:       expr.CmpOpEq,
				Register: 1,
				Data:     subnet.Addr().AsSlice(),
			},
			&expr.Masq{},
		},
	})

	err = conn.Flush()
	if err != nil {
		return fmt.Errorf("flushing nftables changes: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) configureGatewayRedirect(nicIndex int, ingressIndex int, vlanId int, subnet string) error {
	_, gatewayAddr, err := parseGatewaySubnet(subnet)
	if err != nil {
		return err
	}

	gateway, err := netlink.LinkByName(gatewayAdapterName(vlanId))
	if err != nil {
		return fmt.Errorf("getting gateway adapter: %w", err)
	}

	addr := net.IP(gatewayAddr.AsSlice())
	mac := gatewayMacAddress(vlanId)

	err = n.ebpf.SetGatewayConfig(nicIndex, addr, gateway.Attrs().Index, mac)
	if err != nil {
		return fmt.Errorf("setting gateway redirect config: %w", err)
	}

	if gatewayAddr.Is4() {
		err = n.ebpf.SetArpResponse(ingressIndex, addr, mac)
		if err != nil {
			return fmt.Errorf("setting gateway arp response: %w", err)
		}

		return nil
	}

	err = n.ebpf.SetNdpResponse(ingressIndex, addr, mac, true)
	if err != nil {
		return fmt.Errorf("setting gateway ndp response: %w", err)
	}

	err = n.ebpf.SetNdpResponse(ingressIndex, gatewayLinkLocalAddress(vlanId), mac, true)
	if err != nil {
		return fmt.Errorf("setting gateway link local ndp response: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) removeNat(_ context.Context, vlanId int) error {
	err := n.stopAdvertiser(vlanId)
	if err != nil {
		return fmt.Errorf("stopping router advertiser: %w", err)
	}

	for _, family := range []nftables.TableFamily{nftables.TableFamilyIPv4, nftables.TableFamilyIPv6} {
		err := n.removeMasqueradeRule(vlanId, family)
		if err != nil {
			return fmt.Errorf("removing masquerade rule: %w", err)
		}
	}

	err = n.removeLink(gatewayAdapterName(vlanId))
	if err != nil {
		return fmt.Errorf("removing gateway adapter: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) removeMasqueradeRule(vlanId int, family nftables.TableFamily) error {
	conn, err := nftables.New()
	if err != nil {
		return fmt.Errorf("connecting to nftables: %w", err)
	}

	table := &nftables.Table{Name: natTableName, Family: family}

	chain, err := conn.ListChain(table, natChainName(vlanId))
	if err != nil {
		return nil
	}

	conn.DelChain(chain)

	err = conn.Flush()
	if err != nil {
		return fmt.Errorf("flushing nftables changes: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) configureGatewayNeighbours(vlanId int, macAddr net.HardwareAddr, addresses []netip.Addr) error {
	gateway, err := netlink.LinkByName(gatewayAdapterName(vlanId))
	if err != nil {
		return fmt.Errorf("getting gateway adapter: %w", err)
	}

	wanted := make(map[netip.Addr]struct{}, len(addresses))
	for _, address := range addresses {
		wanted[address.Unmap()] = struct{}{}
	}

	existing, err := netlink.NeighList(gateway.Attrs().Index, netlink.FAMILY_ALL)
	if err != nil {
		return fmt.Errorf("listing neighbours on gateway adapter: %w", err)
	}

	for _, neighbour := range existing {
		if !bytes.Equal(neighbour.HardwareAddr, macAddr) {
			continue
		}

		address, ok := netip.AddrFromSlice(neighbour.IP)
		if !ok {
			continue
		}

		if _, ok := wanted[address.Unmap()]; ok {
			continue
		}

		err = deleteGatewayNeighbour(gateway.Attrs().Index, neighbour.IP)
		if err != nil {
			return fmt.Errorf("removing stale neighbour %s from gateway adapter: %w", address, err)
		}
	}

	for _, address := range addresses {
		err = netlink.NeighSet(&netlink.Neigh{
			LinkIndex:    gateway.Attrs().Index,
			Family:       neighbourFamily(address),
			State:        netlink.NUD_PERMANENT,
			IP:           address.AsSlice(),
			HardwareAddr: macAddr,
		})
		if err != nil {
			return fmt.Errorf("setting neighbour %s on gateway adapter: %w", address, err)
		}
	}

	return nil
}

func (n *NetworkServiceServer) removeGatewayRedirect(nicIndex int, ingressIndex int, vlanId int, subnet string) error {
	if subnet == "" {
		return nil
	}

	_, gatewayAddr, err := parseGatewaySubnet(subnet)
	if err != nil {
		return err
	}

	if nicIndex != 0 {
		err = n.ebpf.RemoveGatewayConfig(nicIndex)
		if err != nil {
			return fmt.Errorf("removing gateway redirect config: %w", err)
		}
	}

	if ingressIndex == 0 {
		return nil
	}

	if gatewayAddr.Is4() {
		err = n.ebpf.RemoveArpResponse(ingressIndex, gatewayAddr.AsSlice())
		if err != nil {
			return fmt.Errorf("removing gateway arp response: %w", err)
		}

		return nil
	}

	err = n.ebpf.RemoveNdpResponse(ingressIndex, gatewayAddr.AsSlice())
	if err != nil {
		return fmt.Errorf("removing gateway ndp response: %w", err)
	}

	err = n.ebpf.RemoveNdpResponse(ingressIndex, gatewayLinkLocalAddress(vlanId))
	if err != nil {
		return fmt.Errorf("removing gateway link local ndp response: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) removeGatewayNeighbours(vlanId int, addresses []netip.Addr) error {
	gateway, err := netlink.LinkByName(gatewayAdapterName(vlanId))
	if errIsLinkNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("getting gateway adapter: %w", err)
	}

	for _, address := range addresses {
		err = deleteGatewayNeighbour(gateway.Attrs().Index, address.AsSlice())
		if err != nil {
			return fmt.Errorf("removing neighbour %s from gateway adapter: %w", address, err)
		}
	}

	return nil
}

func neighbourFamily(address netip.Addr) int {
	if address.Is4() {
		return netlink.FAMILY_V4
	}

	return netlink.FAMILY_V6
}

func deleteGatewayNeighbour(linkIndex int, ip net.IP) error {
	family := netlink.FAMILY_V6
	if ip.To4() != nil {
		family = netlink.FAMILY_V4
	}

	err := netlink.NeighDel(&netlink.Neigh{
		LinkIndex: linkIndex,
		Family:    family,
		IP:        ip,
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}
