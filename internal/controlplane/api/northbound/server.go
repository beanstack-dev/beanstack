package northbound

import (
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

func StartConnect(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	options, err := interceptors.ScopedConnectHandlerOptions(dp)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	mapErrors := connect.WithInterceptors(errorInterceptor{})

	handlers := []network.ConnectHandler{
		network.NewConnectHandler(northboundconnect.NewClusterServiceHandler(NewClusterServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewInstanceServiceHandler(NewInstanceServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewVolumeServiceHandler(NewVolumeServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewNetworkServiceHandler(NewNetworkServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewVipServiceHandler(NewVipServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewPoolServiceHandler(NewPoolServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewEventServiceHandler(NewEventServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewImagesServiceHandler(NewImagesServiceServer(config.C.Images.StoragePath, config.C.Images.TempPath), options, mapErrors)),
	}

	network.ConnectServe(ctx, "northbound", listener, handlers...)

	return nil
}
