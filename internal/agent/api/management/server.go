package management

import (
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, tlsConfigProvider tlsConfig.Provider, mediator mediatr.Mediator, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	handlers := []network.ConnectHandler{
		network.NewConnectHandler(managementconnect.NewContainerServiceHandler(NewContainerServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewMicroVmServiceHandler(NewMicroVMServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewVmServiceHandler(NewVMServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewNodeServiceHandler(NewNodeServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewNetworkServiceHandler(NewNetworkServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewVolumeServiceHandler(NewVolumeServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewEventServiceHandler(NewEventServiceServer(mediator), options)),
	}

	network.ConnectServeTLS(ctx, "management", listener, tlsConfigProvider.ServerConfig(), handlers...)

	return nil
}
