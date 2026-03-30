package api

import (
	"beanstack/api/networkmanager"
	"beanstack/internal/networkmanager/bpf"
	"beanstack/internal/shared/logging"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

type NetworkServiceOptions struct {
	BridgePrefix string
	VxlanPrefix  string
}

type NetworkServiceServer struct {
	networkmanager.UnimplementedNetworkServiceServer

	opts NetworkServiceOptions

	mu           sync.Mutex
	networkLocks map[int]struct{}
	adapterLocks map[string]struct{}

	ebpf bpf.Manager
}

func NewNetworkServiceServer(opts NetworkServiceOptions) *NetworkServiceServer {
	return &NetworkServiceServer{
		opts: opts,

		networkLocks: make(map[int]struct{}),
		adapterLocks: make(map[string]struct{}),

		ebpf: bpf.Instance,
	}
}

func (n *NetworkServiceServer) ConfigureNetwork(
	ctx context.Context,
	request *networkmanager.ConfigureNetworkRequest,
) (*networkmanager.ConfigureNetworkResponse, error) {
	vni := int(request.GetVni())
	port := uint16(request.GetVxlanPort())
	sourceAddr := net.ParseIP(request.GetVxlanSourceAddr())
	if sourceAddr == nil {
		return nil, fmt.Errorf("invalid source address %q", request.GetVxlanSourceAddr())
	}

	err := n.runLockedNetwork(vni, func() error {
		return n.configureNetwork(ctx, vni, port, sourceAddr)
	})
	if err != nil {
		return nil, err
	}

	return &networkmanager.ConfigureNetworkResponse{}, nil
}

func (n *NetworkServiceServer) RemoveNetwork(
	ctx context.Context,
	request *networkmanager.RemoveNetworkRequest,
) (*networkmanager.RemoveNetworkResponse, error) {
	vni := int(request.GetVni())

	err := n.runLockedNetwork(vni, func() error {
		return n.removeNetwork(ctx, vni)
	})
	if err != nil {
		return nil, err
	}

	return &networkmanager.RemoveNetworkResponse{}, nil
}

func (n *NetworkServiceServer) ConfigureAdapter(ctx context.Context, request *networkmanager.ConfigureAdapterRequest) (*networkmanager.ConfigureAdapterResponse, error) {
	vni := int(request.GetVni())
	name := request.GetName()
	multiQueueTap := request.GetMultiQueueTap()

	n.mu.Lock()
	_, networkLocked := n.networkLocks[vni]

	if networkLocked {
		n.mu.Unlock()
		// TODO: use some kind of error code so that the agent can detect and retry this
		return nil, busyError
	}

	_, adapterLocked := n.adapterLocks[name]

	if adapterLocked {
		n.mu.Unlock()
		return nil, busyError
	}

	n.networkLocks[vni] = struct{}{}
	n.adapterLocks[name] = struct{}{}
	n.mu.Unlock()

	defer func() {
		n.mu.Lock()
		delete(n.networkLocks, vni)
		delete(n.adapterLocks, name)
		n.mu.Unlock()
	}()

	err := n.configureAdapter(ctx, name, vni, multiQueueTap)
	if err != nil {
		return nil, err
	}

	return &networkmanager.ConfigureAdapterResponse{}, nil
}

func (n *NetworkServiceServer) RemoveAdapter(ctx context.Context, request *networkmanager.RemoveAdapterRequest) (*networkmanager.RemoveAdapterResponse, error) {
	name := request.GetName()

	n.mu.Lock()
	_, adapterLocked := n.adapterLocks[name]

	if adapterLocked {
		n.mu.Unlock()
		return nil, busyError
	}

	n.adapterLocks[name] = struct{}{}
	n.mu.Unlock()

	defer func() {
		n.mu.Lock()
		delete(n.adapterLocks, name)
		n.mu.Unlock()
	}()

	err := n.removeAdapter(ctx, name)
	if err != nil {
		return nil, err
	}

	return &networkmanager.RemoveAdapterResponse{}, nil
}

var busyError = errors.New("busy")

func (n *NetworkServiceServer) runLockedNetwork(vni int, fn func() error) error {
	n.mu.Lock()
	_, locked := n.networkLocks[vni]

	if locked {
		n.mu.Unlock()
		// TODO: use some kind of error code so that the agent can detect and retry this
		return busyError
	}

	n.networkLocks[vni] = struct{}{}
	n.mu.Unlock()

	defer func() {
		n.mu.Lock()
		delete(n.networkLocks, vni)
		n.mu.Unlock()
	}()

	return fn()
}

func (n *NetworkServiceServer) configureNetwork(_ context.Context, vni int, port uint16, sourceAddr net.IP) error {
	logging.Logger.Infof("configuring network %d", vni)
	bridge, err := n.configureBridge(vni)
	if err != nil {
		return err
	}

	// TODO: reenable vxlan
	/*vxlan, err := n.configureVxlan(vni, port, sourceAddr)
	if err != nil {
		return err
	}

	err = netlink.LinkSetMaster(vxlan, bridge)
	if err != nil {
		return fmt.Errorf("connecting vxlan to bridge: %w", err)
	}

	err = netlink.LinkSetUp(vxlan)
	if err != nil {
		return fmt.Errorf("bringing up vxlan: %w", err)
	}*/

	err = netlink.LinkSetUp(bridge)
	if err != nil {
		return fmt.Errorf("bringing up bridge: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) configureBridge(vni int) (netlink.Link, error) {
	name := n.bridgeName(vni)

	bridge, err := netlink.LinkByName(name)
	if err == nil {
		return bridge, nil
	}

	if !errIsLinkNotFound(err) {
		return nil, fmt.Errorf("getting bridge: %w", err)
	}

	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = name

	bridge = &netlink.Bridge{
		LinkAttrs: linkAttrs,
	}

	err = netlink.LinkAdd(bridge)
	if err != nil {
		return nil, fmt.Errorf("creating bridge: %w", err)
	}

	err = os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/addr_gen_mode", name), []byte("1"), 0o644)
	if err != nil {
		return nil, fmt.Errorf("configuring address generation mode on bridge: %w", err)
	}

	return bridge, nil
}

func (n *NetworkServiceServer) configureVxlan(vni int, port uint16, sourceAddr net.IP) (netlink.Link, error) {
	name := n.vxlanName(vni)

	vxlan, err := netlink.LinkByName(name)
	if err == nil {
		return vxlan, nil
	}

	if !errIsLinkNotFound(err) {
		return nil, fmt.Errorf("getting vxlan: %w", err)
	}

	linkAttrs := netlink.NewLinkAttrs()
	linkAttrs.Name = name

	vxlan = &netlink.Vxlan{
		LinkAttrs: linkAttrs,
		VxlanId:   vni,
		SrcAddr:   sourceAddr,
		Port:      int(port),
	}

	err = netlink.LinkAdd(vxlan)
	if err != nil {
		return nil, fmt.Errorf("creating vxlan adapter: %w", err)
	}

	err = os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/addr_gen_mode", name), []byte("1"), 0o644)
	if err != nil {
		return nil, fmt.Errorf("configuring address generation mode on vxlan: %w", err)
	}

	return vxlan, nil
}

func (n *NetworkServiceServer) removeNetwork(_ context.Context, vni int) error {
	err := n.removeLink(n.vxlanName(vni))
	if err != nil {
		return fmt.Errorf("removing vxlan: %w", err)
	}

	err = n.removeLink(n.bridgeName(vni))
	if err != nil {
		return fmt.Errorf("removing bridge: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) removeLink(name string) error {
	bridge, err := netlink.LinkByName(name)
	if errIsLinkNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("getting link %s: %w", name, err)
	}

	err = netlink.LinkDel(bridge)
	if err != nil {
		return fmt.Errorf("deleting link %s: %w", name, err)
	}

	return nil
}

func (n *NetworkServiceServer) bridgeName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.BridgePrefix, vni)
}

func (n *NetworkServiceServer) vxlanName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.VxlanPrefix, vni)
}

func createTap(name string, multiQueue bool) (retErr error) {
	fd, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("opening /dev/net/tun: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer fd.Close()

	ifr, err := unix.NewIfreq(name)
	if err != nil {
		return fmt.Errorf("creating ifreq for %s: %w", name, err)
	}

	var flags uint16 = unix.IFF_TAP | unix.IFF_NO_PI | unix.IFF_VNET_HDR
	if multiQueue {
		flags |= unix.IFF_MULTI_QUEUE
	}

	ifr.SetUint16(flags)

	err = unix.IoctlIfreq(int(fd.Fd()), unix.TUNSETIFF, ifr)
	if err != nil {
		return fmt.Errorf("configuring tap on %s: %w", name, err)
	}

	_, _, errno := unix.Syscall(unix.SYS_IOCTL, fd.Fd(), unix.TUNSETPERSIST, 1)
	if errno != 0 {
		return fmt.Errorf("persisting tap %s: %w", name, err)
	}

	return nil
}

func (n *NetworkServiceServer) configureAdapter(_ context.Context, name string, vni int, multiQueueTap bool) error {
	_, err := netlink.LinkByName(name)
	if err != nil {
		var notFound netlink.LinkNotFoundError
		if !errors.As(err, &notFound) {
			return fmt.Errorf("getting tap: %w", err)
		}

		err := createTap(name, multiQueueTap)

		//linkAttrs := netlink.NewLinkAttrs()
		//linkAttrs.Name = name
		//err := netlink.LinkAdd(&netlink.Tuntap{
		//	LinkAttrs:  linkAttrs,
		//	Mode:       netlink.TUNTAP_MODE_TAP,
		//	Flags:      netlink.TUNTAP_MULTI_QUEUE_DEFAULTS | netlink.TUNTAP_VNET_HDR,
		//	NonPersist: false,
		//})
		if err != nil {
			return fmt.Errorf("creating tap: %w", err)
		}
	}

	tap, err := netlink.LinkByName(name)
	if err != nil {
		return fmt.Errorf("getting tap after creation: %w", err)
	}

	bridge, err := netlink.LinkByName(n.bridgeName(vni))
	if err != nil {
		return fmt.Errorf("getting bridge: %w", err)
	}

	err = os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/addr_gen_mode", name), []byte("1"), 0o644)
	if err != nil {
		return fmt.Errorf("configuring address generation mode: %w", err)
	}

	err = netlink.LinkSetUp(tap)
	if err != nil {
		return fmt.Errorf("bringing tap up: %w", err)
	}

	if tap.Attrs().MasterIndex != bridge.Attrs().Index {
		err := netlink.LinkSetMaster(tap, bridge)
		if err != nil {
			return fmt.Errorf("error joining tap to bridge: %w", err)
		}
	}

	err = n.ebpf.AttachVmXDP(tap.Attrs().Index)
	if err != nil {
		return fmt.Errorf("configuring xdp on %s: %w", name, err)
	}

	err = n.ebpf.AttachVmTCX(tap.Attrs().Index)
	if err != nil {
		return fmt.Errorf("configuring tcx on %s: %w", name, err)
	}

	return nil
}

func (n *NetworkServiceServer) removeAdapter(_ context.Context, name string) error {
	// TODO: does this need to remove the ebpf objects or do they get cleaned up automatically?
	err := n.removeLink(name)
	if err != nil {
		return fmt.Errorf("removing adapter: %w", err)
	}

	return nil
}

func errIsLinkNotFound(err error) bool {
	var notFound netlink.LinkNotFoundError
	return errors.As(err, &notFound)
}
