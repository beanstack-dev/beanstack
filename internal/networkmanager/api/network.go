package api

import (
	"beanstack/api/networkmanager"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/vishvananda/netlink"
)

type NetworkServiceOptions struct {
	BridgeAgentUnitNamePrefix  string
	BridgeAgentUserNamePrefix  string
	BridgeAgentVethPrefix      string
	BridgeAgentNetnsPathPrefix string
	BridgePrefix               string
	VxlanPrefix                string

	BridgeAgentPath string
	NetnsHelperPath string

	VxlanSource net.IP
	VxlanPort   int
}

type NetworkServiceServer struct {
	networkmanager.UnimplementedNetworkServiceServer

	opts NetworkServiceOptions

	mu    sync.Mutex
	locks map[int]struct{}
}

func NewNetworkServiceServer(opts NetworkServiceOptions) *NetworkServiceServer {
	return &NetworkServiceServer{
		opts: opts,

		locks: make(map[int]struct{}),
	}
}

func (n *NetworkServiceServer) ConfigureNetwork(
	ctx context.Context,
	request *networkmanager.ConfigureNetworkRequest,
) (*networkmanager.ConfigureNetworkResponse, error) {
	vni := int(request.GetVni())

	err := n.runLocked(vni, func() error {
		return n.configureNetwork(ctx, vni)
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

	err := n.runLocked(vni, func() error {
		return n.removeNetwork(ctx, vni)
	})
	if err != nil {
		return nil, err
	}

	return &networkmanager.RemoveNetworkResponse{}, nil
}

func (n *NetworkServiceServer) runLocked(vni int, fn func() error) error {
	n.mu.Lock()
	_, alreadyRunning := n.locks[vni]

	if alreadyRunning {
		n.mu.Unlock()
		// TODO: use some kind of error code so that the agent can detect and retry this
		return errors.New("network is already being configured")
	}

	n.locks[vni] = struct{}{}
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.locks, vni)
		n.mu.Unlock()
	}()

	return fn()
}

func (n *NetworkServiceServer) configureNetwork(_ context.Context, vni int) error {
	bridge, err := n.configureBridge(vni)
	if err != nil {
		return err
	}

	vxlan, err := n.configureVxlan(vni)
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

	err = n.configureAgentNetwork(vni, bridge)
	if err != nil {
		return fmt.Errorf("configuring networking for bridge agent: %w", err)
	}

	err = n.configureAgent(vni)
	if err != nil {
		return fmt.Errorf("configuring bridge agent: %w", err)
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

	return bridge, nil
}

func (n *NetworkServiceServer) configureVxlan(vni int) (netlink.Link, error) {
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
		SrcAddr:   n.opts.VxlanSource,
		Port:      n.opts.VxlanPort,
	}

	err = netlink.LinkAdd(vxlan)
	if err != nil {
		return nil, fmt.Errorf("creating vxlan adapter: %w", err)
	}

	return vxlan, nil
}

func (n *NetworkServiceServer) configureAgentNetwork(vni int, bridge netlink.Link) error {
	vethName := n.agentVethName(vni)
	netnsPath := n.netnsPath(vni)

	cmd := exec.Command(n.opts.NetnsHelperPath,
		"--environment=DEVELOPMENT",
		"--netns-path="+netnsPath,
		"--veth-name="+vethName,
		"--addresses=169.254.169.254/32",
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("running netns helper: %w", err)
	}

	veth, err := netlink.LinkByName(vethName)
	if err != nil {
		return fmt.Errorf("getting veth: %w", err)
	}

	err = netlink.LinkSetUp(veth)
	if err != nil {
		return fmt.Errorf("bringing up veth: %w", err)
	}

	err = netlink.LinkSetMaster(veth, bridge)
	if err != nil {
		return fmt.Errorf("connecting veth for bridge agent to bridge: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) configureAgent(vni int) error {
	unitName := n.agentUnitName(vni)
	userName := n.agentUserName(vni)

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	sd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")

	var path string

	err = sd.Call("org.freedesktop.systemd1.Manager.GetUnit", 0, unitName+".socket").Store(&path)
	if err == nil {
		fmt.Printf("unit path: %s\n", path)
		// unit is running already, nothing to be done
		// TODO: check if *either* socket or service exists
		// if both exist: nothing to be done
		// if only one exist, stop/remove it before continuing
		// also, set some kind of versioning property on them and compare it to the current program version, and recreate units if the version is different, to accomodate updates
		return nil
	}

	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit" {
		return fmt.Errorf("getting unit: %w", err)
	}

	err = sd.Call("org.freedesktop.systemd1.Manager.StartTransientUnit", 0, unitName+".socket", "replace", []SdProperty{
		{
			Name:  "Description",
			Value: dbus.MakeVariant(fmt.Sprintf("Socket activation for beanstack bridge agent for VNI %d", vni)),
		},
		{
			Name: "Listen",
			Value: dbus.MakeVariant([]SdSocketListen{
				{
					Type:    "Stream",
					Address: "80",
				},
			}),
		},
		{
			Name:  "Accept",
			Value: dbus.MakeVariant(false),
		},
		{
			Name:  "NetworkNamespacePath",
			Value: dbus.MakeVariant(n.netnsPath(vni)),
		},
	}, []SdAuxiliaryService{
		{
			Name: unitName + ".service",
			Properties: []SdProperty{
				{
					Name:  "Description",
					Value: dbus.MakeVariant(fmt.Sprintf("Beanstack bridge agent for VNI %d", vni)),
				},
				{
					Name:  "Type",
					Value: dbus.MakeVariant("notify"),
				},
				{
					Name: "ExecStartEx",
					Value: dbus.MakeVariant([]SdExecEx{
						{
							Path: n.opts.BridgeAgentPath,
							Args: []string{
								n.opts.BridgeAgentPath,
								"--environment=DEVELOPMENT",
								"--agent-sock=/tmp/beanstack/agent.sock",
								fmt.Sprintf("--vni=%d", vni),
							},
						},
					}),
				},
				{
					Name:  "DynamicUser",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "User",
					Value: dbus.MakeVariant(userName),
				},
				{
					Name:  "Group",
					Value: dbus.MakeVariant(userName),
				},
				{
					Name:  "Restart",
					Value: dbus.MakeVariant("always"),
				},
				{
					Name:  "PrivateIPC",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "PrivateTmp",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "PrivateDevices",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "PrivateNetwork",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "ProtectSystem",
					Value: dbus.MakeVariant("strict"),
				},
				{
					Name:  "ProtectHome",
					Value: dbus.MakeVariant("yes"),
				},
				{
					Name:  "ProtectHostname",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "ProtectClock",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "ProtectKernelTunables",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "ProtectKernelModules",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "ProtectKernelLogs",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "ProtectControlGroups",
					Value: dbus.MakeVariant(true),
				},
				{
					Name:  "RestrictRealtime",
					Value: dbus.MakeVariant(true),
				},
			},
		},
	}).Err
	if err != nil {
		return err
	}

	return nil
}

func (n *NetworkServiceServer) removeNetwork(_ context.Context, vni int) error {
	// we remove the vxlan first so that the evpn can remove this node from the VNI
	// after that we remove the agent, so that if agent removal fails we still have the agent network and the bridge
	// that way, if the network is configured again after failing to properly remove it we don't have to worry about
	// the agent still hanging around without being connected to the correct bridge

	err := n.removeLink(n.vxlanName(vni))
	if err != nil {
		return fmt.Errorf("removing vxlan: %w", err)
	}

	err = n.removeAgent(vni)
	if err != nil {
		return fmt.Errorf("removing bridge agent: %w", err)
	}

	err = n.removeAgentNetwork(vni)
	if err != nil {
		return fmt.Errorf("removing bridge agent network: %w", err)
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

func (n *NetworkServiceServer) removeAgentNetwork(vni int) error {
	cmd := exec.Command(n.opts.NetnsHelperPath,
		"--environment=DEVELOPMENT",
		"--netns-path="+n.netnsPath(vni),
		"--delete=true",
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("running netns helper: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) removeAgent(vni int) error {
	unitName := n.agentUnitName(vni)

	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("connecting to dbus: %w", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer conn.Close()

	sd := conn.Object("org.freedesktop.systemd1", "/org/freedesktop/systemd1")

	err = sd.Call("org.freedesktop.systemd1.Manager.StopUnit", 0, unitName+".socket", "replace").Err

	var dbusErr dbus.Error
	if err != nil && (!errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit") {
		return fmt.Errorf("stopping socket unit: %w", err)
	}

	err = sd.Call("org.freedesktop.systemd1.Manager.ResetFailedUnit", 0, unitName+".socket").Err

	if err != nil && (!errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit") {
		return fmt.Errorf("resetting failed socket unit: %w", err)
	}

	err = sd.Call("org.freedesktop.systemd1.Manager.StopUnit", 0, unitName+".service", "replace").Err

	if err != nil && (!errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit") {
		return fmt.Errorf("stopping service unit: %w", err)
	}

	err = sd.Call("org.freedesktop.systemd1.Manager.ResetFailedUnit", 0, unitName+".service").Err

	if err != nil && (!errors.As(err, &dbusErr) || dbusErr.Name != "org.freedesktop.systemd1.NoSuchUnit") {
		return fmt.Errorf("resetting failed service unit: %w", err)
	}

	return nil
}

func (n *NetworkServiceServer) bridgeName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.BridgePrefix, vni)
}

func (n *NetworkServiceServer) vxlanName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.VxlanPrefix, vni)
}

func (n *NetworkServiceServer) agentUnitName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.BridgeAgentUnitNamePrefix, vni)
}

func (n *NetworkServiceServer) agentVethName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.BridgeAgentVethPrefix, vni)
}

func (n *NetworkServiceServer) netnsPath(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.BridgeAgentNetnsPathPrefix, vni)
}

func (n *NetworkServiceServer) agentUserName(vni int) string {
	return fmt.Sprintf("%s%d", n.opts.BridgeAgentUserNamePrefix, vni)
}

type SdProperty struct {
	Name  string
	Value dbus.Variant
}

type SdExecEx struct {
	Path  string
	Args  []string // NOTE: includes arg 0
	Flags []string
}

type SdAuxiliaryService struct {
	Name       string
	Properties []SdProperty
}

type SdSocketListen struct {
	Type    string
	Address string
}

func errIsLinkNotFound(err error) bool {
	var notFound netlink.LinkNotFoundError
	return errors.As(err, &notFound)
}
