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
)

type NetworkServiceOptions struct {
	Parent string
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
	vlanId := int(request.GetVlanId())

	err := n.runLockedNetwork(vlanId, func() error {
		return n.configureNetwork(ctx, vlanId)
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
	vlanId := int(request.GetVlanId())

	err := n.runLockedNetwork(vlanId, func() error {
		return n.removeNetwork(ctx, vlanId)
	})
	if err != nil {
		return nil, err
	}

	return &networkmanager.RemoveNetworkResponse{}, nil
}

func (n *NetworkServiceServer) ConfigureAdapter(ctx context.Context, request *networkmanager.ConfigureAdapterRequest) (*networkmanager.ConfigureAdapterResponse, error) {
	vlanId := int(request.GetVlanId())
	name := request.GetName()
	macAddr, err := net.ParseMAC(request.GetMacAddr())
	if err != nil {
		return nil, fmt.Errorf("invalid MAC address %q: %w", request.GetMacAddr(), err)
	}

	n.mu.Lock()
	_, networkLocked := n.networkLocks[vlanId]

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

	n.networkLocks[vlanId] = struct{}{}
	n.adapterLocks[name] = struct{}{}
	n.mu.Unlock()

	defer func() {
		n.mu.Lock()
		delete(n.networkLocks, vlanId)
		delete(n.adapterLocks, name)
		n.mu.Unlock()
	}()

	err = n.configureAdapter(ctx, name, vlanId, macAddr)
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

func (n *NetworkServiceServer) runLockedNetwork(vlanId int, fn func() error) error {
	n.mu.Lock()
	_, locked := n.networkLocks[vlanId]

	if locked {
		n.mu.Unlock()
		// TODO: use some kind of error code so that the agent can detect and retry this
		return busyError
	}

	n.networkLocks[vlanId] = struct{}{}
	n.mu.Unlock()

	defer func() {
		n.mu.Lock()
		delete(n.networkLocks, vlanId)
		n.mu.Unlock()
	}()

	return fn()
}

func (n *NetworkServiceServer) configureNetwork(_ context.Context, vlanId int) error {
	logging.Logger.Infof("configuring vlan %d", vlanId)
	vlan, err := n.configureVlan(vlanId)
	if err != nil {
		return err
	}

	err = os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/addr_gen_mode", n.vlanName(vlanId)), []byte("1"), 0o644)
	if err != nil {
		return fmt.Errorf("configuring address generation mode: %w", err)
	}

	err = netlink.LinkSetUp(vlan)
	if err != nil {
		return fmt.Errorf("bringing up vlan %d: %w", vlanId, err)
	}

	return nil
}

func (n *NetworkServiceServer) configureVlan(vlanId int) (netlink.Link, error) {
	parent, err := netlink.LinkByName(n.opts.Parent)
	if err != nil {
		return nil, fmt.Errorf("getting parent interface %q: %w", n.opts.Parent, err)
	}

	name := n.vlanName(vlanId)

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
		VlanId:       vlanId,
		VlanProtocol: netlink.VLAN_PROTOCOL_8021Q,
	}

	err = netlink.LinkAdd(vlan)
	if err != nil {
		return nil, fmt.Errorf("creating vlan %q: %w", name, err)
	}

	return vlan, nil
}

func (n *NetworkServiceServer) removeNetwork(_ context.Context, vlanId int) error {
	err := n.removeLink(n.vlanName(vlanId))
	if err != nil {
		return fmt.Errorf("removing vlan: %w", err)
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

func (n *NetworkServiceServer) vlanName(vlanId int) string {
	return fmt.Sprintf("%s.%d", n.opts.Parent, vlanId)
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
	} else {
		tapLink.Index = tap.Attrs().Index
		err := netlink.LinkModify(tapLink)
		if err != nil {
			return nil, fmt.Errorf("updating macvtap %q: %w", name, err)
		}

		tap = tapLink
	}

	err = os.WriteFile(fmt.Sprintf("/proc/sys/net/ipv6/conf/%s/addr_gen_mode", name), []byte("1"), 0o644)
	if err != nil {
		return nil, fmt.Errorf("configuring address generation mode: %w", err)
	}

	return tap, nil
}

func (n *NetworkServiceServer) configureAdapter(_ context.Context, name string, vlanId int, macAddr net.HardwareAddr) error {
	vlan, err := netlink.LinkByName(n.vlanName(vlanId))
	if err != nil {
		return fmt.Errorf("getting vlan: %w", err)
	}

	tap, err := n.configureMacvtap(name, macAddr, vlan.Attrs().Index)

	err = netlink.LinkSetUp(tap)
	if err != nil {
		return fmt.Errorf("bringing tap up: %w", err)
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
