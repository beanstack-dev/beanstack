package southbound

import (
	"beanstack/api/controlplane/southbound/southboundconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, mediator mediatr.Mediator, tlsConfigProvider tlsConfig.Provider, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	handler := network.NewConnectHandler(southboundconnect.NewInstanceServiceHandler(NewInstanceServiceServer(mediator), options))

	network.ConnectServeTLS(ctx, "southbound", listener, tlsConfigProvider.ServerConfig(), handler)

	return nil
}
