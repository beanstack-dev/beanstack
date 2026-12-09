package northbound

import (
	"beanstack/api/controlplane/northbound/northboundconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
)

type Settings struct {
	SouthboundAddress string
	ImageStoragePath  string
	ImageTempPath     string
}

func StartConnect(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener, settings Settings) error {
	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.ExternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	mapErrors := connect.WithInterceptors(errorInterceptor{})

	handlers := []network.ConnectHandler{
		network.NewConnectHandler(northboundconnect.NewClusterServiceHandler(NewClusterServiceServer(settings.SouthboundAddress), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewInstanceServiceHandler(NewInstanceServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewVolumeServiceHandler(NewVolumeServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewNetworkServiceHandler(NewNetworkServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewVipServiceHandler(NewVipServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewPoolServiceHandler(NewPoolServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewEventServiceHandler(NewEventServiceServer(), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewImagesServiceHandler(NewImagesServiceServer(settings.ImageStoragePath, settings.ImageTempPath), options, mapErrors)),
	}

	network.ConnectServe(ctx, "northbound", listener, handlers...)

	return nil
}
