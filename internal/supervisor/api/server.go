package api

import (
	"beanstack/api/supervisor/supervisorconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
)

func StartConnect(ctx context.Context, listener net.Listener, dp *ioc.DependencyProvider, bootstrapDone chan struct{}, settings Settings) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	handler := network.NewConnectHandler(supervisorconnect.NewBootstrapServiceHandler(NewBootstrapServiceServer(settings, bootstrapDone), options))

	network.ConnectServeTLS(ctx, "supervisor", listener, tlsConfigProvider.ServerConfig(), handler)

	return nil
}
