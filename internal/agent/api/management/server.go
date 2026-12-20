package management

import (
	"beanstack/api/agent/management/managementconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

type Endpoints struct {
	ContainerManagerAPI string
	MicroVMManagerAPI   string
	QemuManagerAPI      string
	NetworkManagerAPI   string
	StorageManagerAPI   string
	VolumeServiceAPI    string
}

func StartConnect(ctx context.Context, dp *ioc.DependencyProvider, mediator mediatr.Mediator, listener net.Listener, endpoints Endpoints) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	handlers := []network.ConnectHandler{
		network.NewConnectHandler(managementconnect.NewContainerServiceHandler(NewContainerServiceServer(endpoints), options)),
		network.NewConnectHandler(managementconnect.NewMicroVmServiceHandler(NewMicroVMServiceServer(endpoints), options)),
		network.NewConnectHandler(managementconnect.NewVmServiceHandler(NewVMServiceServer(endpoints), options)),
		network.NewConnectHandler(managementconnect.NewNodeServiceHandler(NewNodeServiceServer(mediator), options)),
		network.NewConnectHandler(managementconnect.NewNetworkServiceHandler(NewNetworkServiceServer(), options)),
		network.NewConnectHandler(managementconnect.NewVolumeServiceHandler(NewVolumeServiceServer(endpoints), options)),
		network.NewConnectHandler(managementconnect.NewEventServiceHandler(NewEventServiceServer(mediator), options)),
	}

	network.ConnectServeTLS(ctx, "management", listener, tlsConfigProvider.ServerConfig(), handlers...)

	return nil
}
