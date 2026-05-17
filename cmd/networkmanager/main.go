package main

import (
	"beanstack/internal/networkmanager/api"
	"beanstack/internal/networkmanager/args"
	"beanstack/internal/networkmanager/bpf"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/healthCheck"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"beanstack/internal/utils/shutdown"
	"context"
	"errors"
	"net"
	"os"

	"github.com/mdlayher/sdnotify"
	"github.com/vishvananda/netlink"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	args.Parse()
	logging.Init(args.IsProduction())

	logging.Logger.Info("starting beanstack network manager")

	sdNotifier, err := sdnotify.New()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		logging.Logger.Panicf("failed to create systemd notifier: %v", err)
	}

	//goland:noinspection GoUnhandledErrorResult
	defer sdNotifier.Close()

	err = config.Init()
	if err != nil {
		logging.Logger.Panicf("failed to initialize config: %s", err)
	}

	logging.Logger.Infof("config: %+v", config.C)

	err = healthCheck.RunHealthServer(config.C.HealthSocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to start health server: %s", err)
	}

	bpf.Init()

	metadataInterface, err := netlink.LinkByName(config.C.MetadataInterface)
	if err != nil {
		logging.Logger.Panicf("failed to get metadata interface %q: %v", config.C.MetadataInterface, err)
	}

	if _, ok := metadataInterface.(*netlink.Netkit); !ok {
		logging.Logger.Panicf("metadata interface must be netkit")
	}

	err = bpf.Instance.Configure(bpf.Options{
		InterfaceIndex:         uint32(metadataInterface.Attrs().Index),
		MetadataAddressIpv4:    config.C.MetadataIpv4Address,
		MacAddress:             net.HardwareAddr(config.C.MetadataMacAddress),
		SourceAddressBase:      config.C.MetadataSourceAddressBase,
		DestinationAddressBase: config.C.MetadataDestinationAddressBase,
	})
	if err != nil {
		logging.Logger.Panicf("failed to configure metadata interface in ebpf map: %v", err)
	}

	listener, err := network.ListenerForUrl(config.C.SocketPath)
	if err != nil {
		logging.Logger.Panicf("failed to create listener: %s", err)
	}

	err = api.StartGrpc(ctx, listener, config.C)
	if err != nil {
		logging.Logger.Panicf("failed to start grpc server: %s", err)
	}

	logging.Logger.Info("ready")
	err = sdNotifier.Notify(sdnotify.Ready)
	if err != nil {
		logging.Logger.Panicf("failed to notify systemd")
	}

	shutdown.Wait(ctx, cancel)
}
