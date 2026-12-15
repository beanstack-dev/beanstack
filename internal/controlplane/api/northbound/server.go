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
	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.ExternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	mediator := ioc.GetDependency[mediatr.Mediator](dp)

	mapErrors := connect.WithInterceptors(errorInterceptor{})

	handlers := []network.ConnectHandler{
		network.NewConnectHandler(northboundconnect.NewClusterServiceHandler(NewClusterServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewInstanceServiceHandler(NewInstanceServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewVolumeServiceHandler(NewVolumeServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewNetworkServiceHandler(NewNetworkServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewVipServiceHandler(NewVipServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewPoolServiceHandler(NewPoolServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewEventServiceHandler(NewEventServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(northboundconnect.NewImagesServiceHandler(NewImagesServiceServer(mediator), options, mapErrors)),
	}

	network.ConnectServe(ctx, "northbound", listener, handlers...)

	return nil
}
