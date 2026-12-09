package api

import (
	"beanstack/api/osmanager/osmanagerconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
)

func StartConnect(ctx context.Context, listener net.Listener, dp *ioc.DependencyProvider, _ chan struct{}) error {
	//tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)
	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.ExternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	//if bootstrapDone != nil {
	//	osmanager.RegisterBootstrapServiceServer(grpcServer, NewBootstrapServiceServer(config.C.NodeConfigPath, bootstrapDone))
	//} else {
	handlers := []network.ConnectHandler{
		network.NewConnectHandler(osmanagerconnect.NewOsServiceHandler(NewOsServiceServer(), options)),
		network.NewConnectHandler(osmanagerconnect.NewDebugServiceHandler(NewDebugServiceServer(), options)),
		network.NewConnectHandler(osmanagerconnect.NewMachineServiceHandler(NewMachineServiceServer(), options)),
		network.NewConnectHandler(osmanagerconnect.NewComponentServiceHandler(NewComponentServiceServer(), options)),
	}
	//}

	network.ConnectServe(ctx, "os-manager", listener, handlers...)

	return nil
}
