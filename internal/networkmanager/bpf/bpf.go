package bpf

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"syscall"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
)

type Manager interface {
	AttachMetadataRedirect(iface int) error
	AttachArpResponder(iface int) error
	AttachArpResponderEgress(iface int) error
	RemoveArpResponderEgress(iface int) error
	SetMetadataArpResponse(iface int) error
	RemoveMetadataArpResponse(iface int) error
	SetMetadataNdpResponse(iface int) error
	RemoveMetadataNdpResponse(iface int) error
	SetRaSource(iface int, addr net.IP) error
	RemoveRaSource(iface int) error
	AttachXdpPass(iface int) error
	AttachDhcpGuard(iface int, mac net.HardwareAddr, egress bool) error
	RemoveDhcpGuard(iface int) error
	AttachSourceGuard(iface int, egress bool) error
	RemoveSourceGuard(iface int) error
	SetAllowedSourceAddresses(iface int, addrs []netip.Addr) error
	AttachDhcpRelay(iface int) error
	RemoveDhcpRelay(iface int) error
	RemoveMetadataRedirect(iface int) error
	RemoveArpResponder(iface int) error
	SetGatewayConfig(iface int, gatewayAddr net.IP, gatewayIfindex int, gatewayMac net.HardwareAddr) error
	RemoveGatewayConfig(iface int) error
	SetArpResponse(iface int, addr net.IP, mac net.HardwareAddr) error
	RemoveArpResponse(iface int, addr net.IP) error
	AttachNdpResponder(iface int) error
	RemoveNdpResponder(iface int) error
	AttachNdpResponderEgress(iface int) error
	RemoveNdpResponderEgress(iface int) error
	SetNdpResponse(iface int, addr net.IP, mac net.HardwareAddr, router bool) error
	RemoveNdpResponse(iface int, addr net.IP) error
	AttachRelay(iface int) error
	RemoveRelay(iface int) error
	LinkRelay(iface int, peer int) error
	UnlinkRelay(iface int, peer int) error
	io.Closer
}

type manager struct {
	objs      *metadataObjects
	relayObjs *relayObjects
	arpObjs   *arpObjects
	passObjs  *passObjects
	dhcpObjs  *dhcpguardObjects
	relayDhcp *dhcprelayObjects
	srcObjs   *srcguardObjects
	ndpObjs   *ndpObjects

	metadataAddr  net.IP
	metadataAddr6 net.IP
	metadataMac   net.HardwareAddr
}

var Instance *manager

func Init() {
	Instance = &manager{}
}

func (m *manager) Close() error {
	var errs []error

	if m.objs != nil {
		errs = append(errs, m.objs.Close())
	}

	if m.relayObjs != nil {
		errs = append(errs, m.relayObjs.Close())
	}

	if m.arpObjs != nil {
		errs = append(errs, m.arpObjs.Close())
	}

	if m.passObjs != nil {
		errs = append(errs, m.passObjs.Close())
	}

	if m.dhcpObjs != nil {
		errs = append(errs, m.dhcpObjs.Close())
	}

	if m.srcObjs != nil {
		errs = append(errs, m.srcObjs.Close())
	}

	if m.relayDhcp != nil {
		errs = append(errs, m.relayDhcp.Close())
	}

	if m.ndpObjs != nil {
		errs = append(errs, m.ndpObjs.Close())
	}

	return errors.Join(errs...)
}

type Options struct {
	InterfaceIndex         uint32
	MetadataAddressIpv4    net.IP
	MetadataAddressIpv6    net.IP
	DhcpServiceAddressIpv4 net.IP
	DhcpRelayAddressIpv4   net.IP
	MacAddress             net.HardwareAddr
	SourceAddressBase      net.IP
	DestinationAddressBase net.IP
}

func (m *manager) Configure(opts Options) error {
	if m.objs != nil {
		return errors.New("already configured")
	}

	err := ensureBeanstackBpfDir()
	if err != nil {
		return err
	}

	spec, err := loadMetadata()
	if err != nil {
		return err
	}

	metaAddrV4 := opts.MetadataAddressIpv4.To4()
	if metaAddrV4 == nil {
		return fmt.Errorf("invalid metadata ipv4 address %s: not an ipv4 address", opts.MetadataAddressIpv4)
	}

	metadataAddrIpv4Constant := spec.Variables["metadata_addr_ipv4"]

	err = metadataAddrIpv4Constant.Set(binary.NativeEndian.Uint32(metaAddrV4))
	if err != nil {
		return fmt.Errorf("setting metadata ipv4 address: %w", err)
	}

	metaAddrV6, err := ipv6Words(opts.MetadataAddressIpv6)
	if err != nil {
		return fmt.Errorf("invalid metadata ipv6 address %s: %w", opts.MetadataAddressIpv6, err)
	}

	metadataAddrIpv6Constant := spec.Variables["metadata_addr_ipv6"]

	err = metadataAddrIpv6Constant.Set(metaAddrV6)
	if err != nil {
		return fmt.Errorf("setting metadata ipv6 address: %w", err)
	}

	var objs metadataObjects

	err = spec.LoadAndAssign(&objs, nil)
	if err != nil {
		return fmt.Errorf("loading ebpf objects: %w", err)
	}

	m.objs = &objs

	relaySpec, err := loadRelay()
	if err != nil {
		return err
	}

	var relayObjs relayObjects

	err = relaySpec.LoadAndAssign(&relayObjs, nil)
	if err != nil {
		return fmt.Errorf("loading peer ebpf objects: %w", err)
	}

	m.relayObjs = &relayObjs

	arpSpec, err := loadArp()
	if err != nil {
		return err
	}

	var arpObjs arpObjects

	err = arpSpec.LoadAndAssign(&arpObjs, nil)
	if err != nil {
		return fmt.Errorf("loading arp ebpf objects: %w", err)
	}

	m.arpObjs = &arpObjs

	passSpec, err := loadPass()
	if err != nil {
		return err
	}

	var passObjs passObjects

	err = passSpec.LoadAndAssign(&passObjs, nil)
	if err != nil {
		return fmt.Errorf("loading pass ebpf objects: %w", err)
	}

	m.passObjs = &passObjs

	dhcpSpec, err := loadDhcpguard()
	if err != nil {
		return err
	}

	var dhcpObjs dhcpguardObjects

	err = dhcpSpec.LoadAndAssign(&dhcpObjs, nil)
	if err != nil {
		return fmt.Errorf("loading dhcp guard ebpf objects: %w", err)
	}

	m.dhcpObjs = &dhcpObjs

	srcSpec, err := loadSrcguard()
	if err != nil {
		return err
	}

	var srcObjs srcguardObjects

	err = srcSpec.LoadAndAssign(&srcObjs, nil)
	if err != nil {
		return fmt.Errorf("loading source guard ebpf objects: %w", err)
	}

	m.srcObjs = &srcObjs

	ndpSpec, err := loadNdp()
	if err != nil {
		return err
	}

	var ndpObjs ndpObjects

	err = ndpSpec.LoadAndAssign(&ndpObjs, nil)
	if err != nil {
		return fmt.Errorf("loading ndp responder ebpf objects: %w", err)
	}

	m.ndpObjs = &ndpObjs

	dhcpRelaySpec, err := loadDhcprelay()
	if err != nil {
		return err
	}

	var dhcpRelayObjs dhcprelayObjects

	err = dhcpRelaySpec.LoadAndAssign(&dhcpRelayObjs, &ebpf.CollectionOptions{
		Maps: ebpf.MapOptions{PinPath: "/sys/fs/bpf/beanstack"},
	})
	if err != nil {
		return fmt.Errorf("loading dhcp relay ebpf objects: %w", err)
	}

	m.relayDhcp = &dhcpRelayObjs
	m.metadataAddr = opts.MetadataAddressIpv4
	m.metadataAddr6 = opts.MetadataAddressIpv6
	m.metadataMac = opts.MacAddress

	if len(opts.MacAddress) != 6 {
		return fmt.Errorf("invalid mac address %s", opts.MacAddress)
	}

	if len(opts.SourceAddressBase) != 16 {
		return fmt.Errorf("invalid source base address %s", opts.SourceAddressBase)
	}

	if len(opts.DestinationAddressBase) != 16 {
		return fmt.Errorf("invalid destination base address %s", opts.DestinationAddressBase)
	}

	cfg := metadataMetaConfig{
		Iface:     opts.InterfaceIndex,
		MacAddr:   [6]uint8(opts.MacAddress),
		SaddrBase: [16]uint8(opts.SourceAddressBase),
		DaddrBase: [16]uint8(opts.DestinationAddressBase),
	}

	err = m.objs.MetadataServiceConfig.Update(uint32(0), cfg, 0)
	if err != nil {
		return fmt.Errorf("updating ebpf cfg map: %w", err)
	}

	err = attachNetkit(int(opts.InterfaceIndex), m.objs.NkPrimary, ebpf.AttachNetkitPrimary, "/sys/fs/bpf/beanstack/metadata-primary")
	if err != nil {
		return fmt.Errorf("attaching metadata tcx prog: %w", err)
	}

	err = attachTcx(int(opts.InterfaceIndex), m.objs.DeliverMetadataResponseToVm, ebpf.AttachTCXIngress, "/sys/fs/bpf/beanstack/metadata-ingress")
	if err != nil {
		return fmt.Errorf("attaching metadata response-delivery tcx prog: %w", err)
	}

	dhcpServer := opts.DhcpServiceAddressIpv4.To4()
	if dhcpServer == nil {
		return fmt.Errorf("invalid dhcp service address %s", opts.DhcpServiceAddressIpv4)
	}

	dhcpRelay := opts.DhcpRelayAddressIpv4.To4()
	if dhcpRelay == nil {
		return fmt.Errorf("invalid dhcp relay address %s", opts.DhcpRelayAddressIpv4)
	}

	dhcpCfg := dhcprelayDhcpConfig{
		Iface:       opts.InterfaceIndex,
		ServerAddr:  binary.NativeEndian.Uint32(dhcpServer),
		RelayAddr:   binary.NativeEndian.Uint32(dhcpRelay),
		MacAddr:     [6]uint8(opts.MacAddress),
		DaddrBase:   [16]uint8(opts.DestinationAddressBase),
		ServerAddr6: [16]uint8(netdev.LinkLocalFromMac(opts.MacAddress)),
	}

	err = m.relayDhcp.DhcpRelayConfig.Update(uint32(0), dhcpCfg, 0)
	if err != nil {
		return fmt.Errorf("updating dhcp relay cfg map: %w", err)
	}

	err = attachTcx(int(opts.InterfaceIndex), m.relayDhcp.DeliverDhcpToInstance, ebpf.AttachTCXIngress, "/sys/fs/bpf/beanstack/dhcp-ingress")
	if err != nil {
		return fmt.Errorf("attaching dhcp delivery tcx prog: %w", err)
	}

	return nil
}

func (m *manager) RemoveMetadataRedirect(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-tcx", iface))
}

func (m *manager) RemoveArpResponder(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-xdp", iface))
}

func (m *manager) unpin(path string) error {
	xdpLink, err := link.LoadPinnedLink(path, nil)
	if errors.Is(err, syscall.ENOENT) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}

	defer logging.CloseAndLog(context.Background(), xdpLink, "xdp link")

	err = xdpLink.Unpin()
	if err != nil {
		return fmt.Errorf("unpinning xdp prog: %w", err)
	}

	return nil
}

func (m *manager) AttachMetadataRedirect(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-tcx", iface)

	err := attachTcx(iface, m.objs.RedirectToMetadataService, ebpf.AttachTCXEgress, pinName)
	if err != nil {
		return fmt.Errorf("attaching metadata redirect program to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) AttachArpResponder(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-xdp", iface)

	err := attachXdp(iface, m.arpObjs.ArpResponder, pinName)
	if err != nil {
		return fmt.Errorf("attaching arp responder to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) AttachArpResponderEgress(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-arp", iface)

	err := attachTcx(iface, m.arpObjs.ArpResponderEgress, ebpf.AttachTCXEgress, pinName)
	if err != nil {
		return fmt.Errorf("attaching egress arp responder to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveArpResponderEgress(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-arp", iface))
}

func (m *manager) SetMetadataArpResponse(iface int) error {
	err := m.SetArpResponse(iface, m.metadataAddr, m.metadataMac)
	if err != nil {
		return fmt.Errorf("adding metadata arp response for interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveMetadataArpResponse(iface int) error {
	err := m.RemoveArpResponse(iface, m.metadataAddr)
	if err != nil {
		return fmt.Errorf("removing metadata arp response for interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) SetMetadataNdpResponse(iface int) error {
	err := m.SetNdpResponse(iface, m.metadataAddr6, m.metadataMac, false)
	if err != nil {
		return fmt.Errorf("adding metadata ndp response for interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveMetadataNdpResponse(iface int) error {
	err := m.RemoveNdpResponse(iface, m.metadataAddr6)
	if err != nil {
		return fmt.Errorf("removing metadata ndp response for interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) AttachDhcpGuard(iface int, mac net.HardwareAddr, egress bool) error {
	if len(mac) != 6 {
		return fmt.Errorf("invalid client mac address %s", mac)
	}

	err := m.dhcpObjs.DhcpClients.Update(netdev.Ifindex(iface), dhcpguardDhcpClient{Mac: [6]uint8(mac)}, 0)
	if err != nil {
		return fmt.Errorf("updating dhcp clients map: %w", err)
	}

	prog := m.dhcpObjs.DropIllegalDhcp
	attach := ebpf.AttachTCXIngress

	if egress {
		prog = m.dhcpObjs.DropIllegalDhcpEgress
		attach = ebpf.AttachTCXEgress
	}

	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-dhcp", iface)

	err = attachTcxFirst(iface, prog, attach, pinName)
	if err != nil {
		return fmt.Errorf("attaching dhcp guard to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveDhcpGuard(iface int) error {
	err := m.dhcpObjs.DhcpClients.Delete(netdev.Ifindex(iface))
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("deleting dhcp clients map entry: %w", err)
	}

	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-dhcp", iface))
}

func ipv6Words(addr net.IP) ([4]uint32, error) {
	var words [4]uint32

	if addr.To4() != nil {
		return words, errors.New("not an ipv6 address")
	}

	addr16 := addr.To16()
	if addr16 == nil {
		return words, errors.New("not a 16 byte address")
	}

	for i := range words {
		words[i] = binary.NativeEndian.Uint32(addr16[i*4 : i*4+4])
	}

	return words, nil
}

func sourceAddressKey(iface int, addr netip.Addr) srcguardSrcAddrKey {
	return srcguardSrcAddrKey{
		Ifindex: netdev.Ifindex(iface),
		Addr:    addr.As16(),
	}
}

func (m *manager) SetAllowedSourceAddresses(iface int, addrs []netip.Addr) error {
	wanted := make(map[srcguardSrcAddrKey]struct{}, len(addrs))
	for _, addr := range addrs {
		if !addr.IsValid() {
			return fmt.Errorf("invalid source address %s", addr)
		}

		wanted[sourceAddressKey(iface, addr.Unmap())] = struct{}{}
	}

	var (
		key   srcguardSrcAddrKey
		value srcguardSrcAddr
	)

	stale := make([]srcguardSrcAddrKey, 0)

	iter := m.srcObjs.AllowedSourceAddresses.Iterate()
	for iter.Next(&key, &value) {
		if key.Ifindex != netdev.Ifindex(iface) {
			continue
		}

		if _, ok := wanted[key]; ok {
			continue
		}

		stale = append(stale, key)
	}

	err := iter.Err()
	if err != nil {
		return fmt.Errorf("iterating allowed source addresses map: %w", err)
	}

	for _, key := range stale {
		err := m.srcObjs.AllowedSourceAddresses.Delete(key)
		if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
			return fmt.Errorf("deleting allowed source address: %w", err)
		}
	}

	for key := range wanted {
		err := m.srcObjs.AllowedSourceAddresses.Update(key, srcguardSrcAddr{Present: 1}, 0)
		if err != nil {
			return fmt.Errorf("updating allowed source addresses map: %w", err)
		}
	}

	return nil
}

func (m *manager) AttachSourceGuard(iface int, egress bool) error {
	err := m.srcObjs.GuardedInterfaces.Update(netdev.Ifindex(iface), srcguardSrcAddr{Present: 1}, 0)
	if err != nil {
		return fmt.Errorf("updating guarded interfaces map: %w", err)
	}

	prog := m.srcObjs.DropSpoofedSource
	attach := ebpf.AttachTCXIngress

	if egress {
		prog = m.srcObjs.DropSpoofedSourceEgress
		attach = ebpf.AttachTCXEgress
	}

	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-srcguard", iface)

	err = attachTcxFirst(iface, prog, attach, pinName)
	if err != nil {
		return fmt.Errorf("attaching source guard to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveSourceGuard(iface int) error {
	err := m.srcObjs.GuardedInterfaces.Delete(netdev.Ifindex(iface))
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("deleting guarded interfaces map entry: %w", err)
	}

	err = m.SetAllowedSourceAddresses(iface, nil)
	if err != nil {
		return err
	}

	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-srcguard", iface))
}

func (m *manager) AttachDhcpRelay(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-dhcp-relay", iface)

	err := attachTcx(iface, m.relayDhcp.RelayDhcpToService, ebpf.AttachTCXEgress, pinName)
	if err != nil {
		return fmt.Errorf("attaching dhcp relay to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveDhcpRelay(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-dhcp-relay", iface))
}

func (m *manager) SetRaSource(iface int, addr net.IP) error {
	addr16 := addr.To16()
	if addr16 == nil || addr.To4() != nil {
		return fmt.Errorf("ra source %s is not an ipv6 address", addr)
	}

	value := dhcprelayRaSource{Addr: [16]uint8(addr16)}

	err := m.relayDhcp.RaSources.Update(netdev.Ifindex(iface), value, 0)
	if err != nil {
		return fmt.Errorf("updating ra sources map: %w", err)
	}

	return nil
}

func (m *manager) RemoveRaSource(iface int) error {
	err := m.relayDhcp.RaSources.Delete(netdev.Ifindex(iface))
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("deleting ra sources map entry: %w", err)
	}

	return nil
}

func (m *manager) AttachXdpPass(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-xdp-pass", iface)

	err := attachXdp(iface, m.passObjs.XdpPass, pinName)
	if err != nil {
		return fmt.Errorf("attaching xdp pass program to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) SetArpResponse(iface int, addr net.IP, mac net.HardwareAddr) error {
	addr4 := addr.To4()
	if addr4 == nil {
		return fmt.Errorf("invalid arp response address %s", addr)
	}

	key := arpArpResponseKey{
		Ifindex: netdev.Ifindex(iface),
		Addr:    binary.NativeEndian.Uint32(addr4),
	}

	if len(mac) != 6 {
		return fmt.Errorf("arp response mac %s is not a 6 byte address", mac)
	}

	err := m.arpObjs.ArpResponses.Update(key, arpArpResponse{Mac: [6]uint8(mac)}, 0)
	if err != nil {
		return fmt.Errorf("updating arp responses map: %w", err)
	}

	return nil
}

func (m *manager) RemoveArpResponse(iface int, addr net.IP) error {
	addr4 := addr.To4()
	if addr4 == nil {
		return fmt.Errorf("invalid arp response address %s", addr)
	}

	key := arpArpResponseKey{
		Ifindex: netdev.Ifindex(iface),
		Addr:    binary.NativeEndian.Uint32(addr4),
	}

	err := m.arpObjs.ArpResponses.Delete(key)
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("deleting arp responses map entry: %w", err)
	}

	return nil
}

func ndpResponseKey(iface int, addr net.IP) (ndpNdpResponseKey, error) {
	if addr.To4() != nil {
		return ndpNdpResponseKey{}, fmt.Errorf("ndp response address %s is not ipv6", addr)
	}

	addr16 := addr.To16()
	if addr16 == nil {
		return ndpNdpResponseKey{}, fmt.Errorf("invalid ndp response address %s", addr)
	}

	key := ndpNdpResponseKey{
		Ifindex: netdev.Ifindex(iface),
		Addr:    [16]uint8(addr16),
	}

	return key, nil
}

func (m *manager) AttachNdpResponder(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-ndp", iface)

	err := attachTcxFirst(iface, m.ndpObjs.NdpResponder, ebpf.AttachTCXIngress, pinName)
	if err != nil {
		return fmt.Errorf("attaching ndp responder to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveNdpResponder(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-ndp", iface))
}

func (m *manager) AttachNdpResponderEgress(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-ndp-egress", iface)

	err := attachTcx(iface, m.ndpObjs.NdpResponderEgress, ebpf.AttachTCXEgress, pinName)
	if err != nil {
		return fmt.Errorf("attaching egress ndp responder to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveNdpResponderEgress(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-ndp-egress", iface))
}

func (m *manager) SetNdpResponse(iface int, addr net.IP, mac net.HardwareAddr, router bool) error {
	key, err := ndpResponseKey(iface, addr)
	if err != nil {
		return err
	}

	if len(mac) != 6 {
		return fmt.Errorf("ndp response mac %s is not a 6 byte address", mac)
	}

	value := ndpNdpResponse{Mac: [6]uint8(mac)}
	if router {
		value.Router = 1
	}

	err = m.ndpObjs.NdpResponses.Update(key, value, 0)
	if err != nil {
		return fmt.Errorf("updating ndp responses map: %w", err)
	}

	return nil
}

func (m *manager) RemoveNdpResponse(iface int, addr net.IP) error {
	key, err := ndpResponseKey(iface, addr)
	if err != nil {
		return err
	}

	err = m.ndpObjs.NdpResponses.Delete(key)
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("deleting ndp responses map entry: %w", err)
	}

	return nil
}

func (m *manager) SetGatewayConfig(iface int, gatewayAddr net.IP, gatewayIfindex int, gatewayMac net.HardwareAddr) error {
	addr := gatewayAddr.To16()
	if addr == nil {
		return fmt.Errorf("invalid gateway address %s", gatewayAddr)
	}

	if len(gatewayMac) != 6 {
		return fmt.Errorf("gateway mac %s is not a 6 byte address", gatewayMac)
	}

	cfg := metadataGatewayConfig{
		GatewayAddr:    [16]uint8(addr),
		GatewayIfindex: netdev.Ifindex(gatewayIfindex),
		GatewayMac:     [6]uint8(gatewayMac),
	}

	err := m.objs.GatewayConfigs.Update(netdev.Ifindex(iface), cfg, 0)
	if err != nil {
		return fmt.Errorf("updating gateway config map: %w", err)
	}

	return nil
}

func (m *manager) AttachRelay(iface int) error {
	pinName := fmt.Sprintf("/sys/fs/bpf/beanstack/%d-relay", iface)

	err := attachTcx(iface, m.relayObjs.RelayToPeer, ebpf.AttachTCXIngress, pinName)
	if err != nil {
		return fmt.Errorf("attaching relay program to interface %d: %w", iface, err)
	}

	return nil
}

func (m *manager) RemoveRelay(iface int) error {
	return m.unpin(fmt.Sprintf("/sys/fs/bpf/beanstack/%d-relay", iface))
}

func (m *manager) LinkRelay(iface int, peer int) error {
	err := m.relayObjs.RelayPeers.Update(netdev.Ifindex(iface), netdev.Ifindex(peer), 0)
	if err != nil {
		return fmt.Errorf("linking interface %d to %d: %w", iface, peer, err)
	}

	err = m.relayObjs.RelayPeers.Update(netdev.Ifindex(peer), netdev.Ifindex(iface), 0)
	if err != nil {
		return fmt.Errorf("linking interface %d to %d: %w", peer, iface, err)
	}

	return nil
}

func (m *manager) UnlinkRelay(iface int, peer int) error {
	err := m.relayObjs.RelayPeers.Delete(netdev.Ifindex(iface))
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("unlinking interface %d: %w", iface, err)
	}

	err = m.relayObjs.RelayPeers.Delete(netdev.Ifindex(peer))
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("unlinking interface %d: %w", peer, err)
	}

	return nil
}

func (m *manager) RemoveGatewayConfig(iface int) error {
	err := m.objs.GatewayConfigs.Delete(netdev.Ifindex(iface))
	if err != nil && !errors.Is(err, ebpf.ErrKeyNotExist) {
		return fmt.Errorf("deleting gateway config map entry: %w", err)
	}

	return nil
}

func attachWithPin(prog *ebpf.Program, pin string, attachFn func() (link.Link, error)) error {
	pinnedLink, err := link.LoadPinnedLink(pin, nil)

	var newLink link.Link

	defer func() {
		if newLink != nil {
			logging.CloseAndLog(context.Background(), newLink, "tcx link")
		}
	}()

	if err == nil {
		defer logging.CloseAndLog(context.Background(), pinnedLink, "pinned tcx link")

		err := pinnedLink.Update(prog)
		if err != nil {
			if errors.Is(err, syscall.ENOLINK) {
				err := pinnedLink.Unpin()
				if err != nil {
					return fmt.Errorf("unpinning old pin: %w", err)
				}

				newLink, err = attachFn()
				if err != nil {
					return fmt.Errorf("re-attaching %s: %w", pin, err)
				}
			} else {
				return err
			}
		} else {
			return nil
		}
	} else if errors.Is(err, syscall.ENOENT) {
		newLink, err = attachFn()
		if err != nil {
			return fmt.Errorf("attaching %s: %w", pin, err)
		}
	} else {
		return fmt.Errorf("loading pinned link: %w", err)
	}

	err = ensureBeanstackBpfDir()
	if err != nil {
		return err
	}

	err = newLink.Pin(pin)
	if err != nil {
		return fmt.Errorf("pinning link: %w", err)
	}

	return nil
}

func attachTcxFirst(iface int, prog *ebpf.Program, attach ebpf.AttachType, pin string) error {
	return attachWithPin(prog, pin, func() (link.Link, error) {
		return link.AttachTCX(link.TCXOptions{
			Program:   prog,
			Interface: iface,
			Attach:    attach,
			Anchor:    link.Head(),
		})
	})
}

func attachTcx(iface int, prog *ebpf.Program, attach ebpf.AttachType, pin string) error {
	return attachWithPin(prog, pin, func() (link.Link, error) {
		return link.AttachTCX(link.TCXOptions{
			Program:   prog,
			Interface: iface,
			Attach:    attach,
		})
	})
}

func attachNetkit(iface int, prog *ebpf.Program, attach ebpf.AttachType, pin string) error {
	return attachWithPin(prog, pin, func() (link.Link, error) {
		return link.AttachNetkit(link.NetkitOptions{
			Interface: iface,
			Program:   prog,
			Attach:    attach,
		})
	})
}

func attachXdp(iface int, prog *ebpf.Program, pin string) error {
	return attachWithPin(prog, pin, func() (link.Link, error) {
		return link.AttachXDP(link.XDPOptions{
			Program:   prog,
			Interface: iface,
		})
	})
}

func ensureBeanstackBpfDir() error {
	err := os.Mkdir("/sys/fs/bpf/beanstack", 0o755)
	if err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("creating /sys/fs/bpf/beanstack: %w", err)
	}

	return nil
}
