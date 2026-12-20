package management

import (
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/agent/api/apierror"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, tlsConfigProvider tlsConfig.Provider, mediator mediatr.Mediator, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	mapErrors := connect.WithInterceptors(apierror.Interceptor())

	handlers := []network.ConnectHandler{
		network.NewConnectHandler(managementconnect.NewContainerServiceHandler(NewContainerServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(managementconnect.NewMicroVmServiceHandler(NewMicroVMServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(managementconnect.NewVmServiceHandler(NewVMServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(managementconnect.NewNodeServiceHandler(NewNodeServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(managementconnect.NewNetworkServiceHandler(NewNetworkServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(managementconnect.NewVolumeServiceHandler(NewVolumeServiceServer(mediator), options, mapErrors)),
		network.NewConnectHandler(managementconnect.NewEventServiceHandler(NewEventServiceServer(mediator), options, mapErrors)),
	}

	network.ConnectServeTLS(ctx, "management", listener, tlsConfigProvider.ServerConfig(), handlers...)

	return nil
}
