package main

import (
	"beanstack/internal/networkmanager/api"
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/bpf"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/app"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/netdev"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
	"github.com/vishvananda/netlink"
)

type NetworkManagerApp struct{}

func (a *NetworkManagerApp) Name() string {
	return "NetworkManager"
}

func (a *NetworkManagerApp) Init() error {
	args.Parse()
	logging.Init(args.IsProduction())

	err := config.Init()
	if err != nil {
		return fmt.Errorf("failed to initialize config: %w", err)
	}

	logging.Logger.Infof("config: %+v", config.C)

	return nil
}

func (a *NetworkManagerApp) Setup(_ context.Context, _ *ioc.DependencyCollection) error {
	return nil
}

func (a *NetworkManagerApp) Serve(ctx context.Context, _ *ioc.DependencyProvider) error {
	err := healthCheck.RunHealthServer(ctx, config.C.HealthSocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start health server: %s", err)
	}

	bpf.Init()

	metadataInterface, err := netlink.LinkByName(config.C.MetadataInterface)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to get metadata interface %q: %v", config.C.MetadataInterface, err)
	}

	if _, ok := metadataInterface.(*netlink.Netkit); !ok {
		logging.FromContext(ctx).Panicf("metadata interface must be netkit")
	}

	err = bpf.Instance.Configure(bpf.Options{
		InterfaceIndex:         netdev.Ifindex(metadataInterface.Attrs().Index),
		MetadataAddressIpv4:    config.C.MetadataIpv4Address,
		MetadataAddressIpv6:    config.C.MetadataIpv6Address,
		DhcpServiceAddressIpv4: config.C.DhcpServiceIpv4Address,
		DhcpRelayAddressIpv4:   config.C.DhcpRelayIpv4Address,
		MacAddress:             net.HardwareAddr(config.C.MetadataMacAddress),
		SourceAddressBase:      config.C.MetadataSourceAddressBase,
		DestinationAddressBase: config.C.MetadataDestinationAddressBase,
	})
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to configure metadata interface in ebpf map: %v", err)
	}

	listener, err := network.ListenerForURL(config.C.SocketPath)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to create listener: %s", err)
	}

	err = api.StartConnect(ctx, listener, config.C)
	if err != nil {
		logging.FromContext(ctx).Panicf("failed to start api server: %s", err)
	}

	return nil
}

func (a *NetworkManagerApp) Run(ctx context.Context, cancel context.CancelFunc, _ *ioc.DependencyProvider) error {
	shutdown.Wait(ctx, cancel)
	return nil
}

func main() {
	app.Exec(&NetworkManagerApp{})
}
