package southbound

import (
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	mediator := ioc.GetDependency[mediatr.Mediator](dp)

	handler := network.NewConnectHandler(southboundconnect.NewInstanceServiceHandler(NewInstanceServiceServer(mediator), options))

	network.ConnectServeTLS(ctx, "southbound", listener, tlsConfigProvider.ServerConfig(), handler)

	return nil
}
