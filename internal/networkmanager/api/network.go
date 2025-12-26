package api

import (
	"beanstack/api/networkmanager"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/vishvananda/netlink"
)

type NetworkServiceServer struct {
	networkmanager.UnimplementedNetworkServiceServer

	bridgeAgentUnitNamePrefix string
	bridgePrefix              string
	vxlanPrefix               string
	vxlanSource               net.IP
	vxlanPort                 int

	mu    sync.Mutex
	locks map[int]struct{}
}

func NewNetworkServiceServer() *NetworkServiceServer {
	return &NetworkServiceServer{}
}

func (n *NetworkServiceServer) ConfigureNetwork(
	ctx context.Context,
	request *networkmanager.ConfigureNetworkRequest,
) (*networkmanager.ConfigureNetworkResponse, error) {
	vni := int(request.GetVni())

	n.mu.Lock()
	_, alreadyRunning := n.locks[vni]

	if alreadyRunning {
		n.mu.Unlock()
		// TODO: use some kind of error code so that the agent can detect and retry this
		return nil, errors.New("network is already being configured")
	}

	n.locks[vni] = struct{}{}
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.locks, vni)
		n.mu.Unlock()
	}()

	err := n.configureNetwork(ctx, vni)
	if err != nil {
		return nil, err
	}

	return &networkmanager.ConfigureNetworkResponse{}, nil
}

func (n *NetworkServiceServer) configureNetwork(ctx context.Context, vni int) error {
	bridge, err := n.configureBridge(fmt.Sprintf("%s%d", n.bridgePrefix, vni))
	if err != nil {
		return err
	}

	vxlan, err := n.configureVxlan(fmt.Sprintf("%s%d", n.vxlanPrefix, vni), vni, n.vxlanSource, n.vxlanPort)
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
	}

	err = netlink.LinkSetUp(bridge)
	if err != nil {
		return fmt.Errorf("bringing up bridge: %w", err)
	}

	err = n.configureAgent(vni)
	if err != nil {
		return fmt.Errorf("configuring bridge agent: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) configureBridge(name string) (netlink.Link, error) {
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

	return bridge, nil
}

func (n *NetworkServiceServer) configureVxlan(name string, vni int, src net.IP, port int) (netlink.Link, error) {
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
		SrcAddr:   src,
		Port:      port,
	}

	err = netlink.LinkAdd(vxlan)
	if err != nil {
		return nil, fmt.Errorf("creating vxlan adapter: %w", err)
	}

	return vxlan, nil
}

func (n *NetworkServiceServer) configureAgent(vni int) error {
	unitName := fmt.Sprintf("%s%d", n.bridgeAgentUnitNamePrefix, vni)

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	sd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")

	sd.Call("org.freedesktop.systemd1.Manager.GetUnit", 0, unitName)

	return nil
}

func errIsLinkNotFound(err error) bool {
	var notFound netlink.LinkNotFoundError
	return errors.As(err, &notFound)
}
