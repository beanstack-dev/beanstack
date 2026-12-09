package api

import (
	"beanstack/api/networkmanager/networkmanagerconnect"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, listener net.Listener, cfg config.Config) error {
	if cfg.CreateParentInterface {
		err := ensureParentInterface(cfg.ParentInterface)
		if err != nil {
			return fmt.Errorf("ensuring parent interface: %w", err)
		}
	}

	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := networkmanagerconnect.NewNetworkServiceHandler(NewNetworkServiceServer(NetworkServiceOptions{
		Parent:                   cfg.ParentInterface,
		DhcpClientExecutablePath: cfg.DhcpClientExecutablePath,
		MetadataIpv4Address:      cfg.MetadataIpv4Address,
		MetadataIpv6Address:      cfg.MetadataIpv6Address,
	}), options)

	network.ConnectServe(ctx, "network", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
