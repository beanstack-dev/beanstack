package dhcp

import (
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/agent/api/apierror"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"connectrpc.com/connect"
	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, mediator mediatr.Mediator, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := dhcpconnect.NewDhcpServiceHandler(NewDhcpServiceServer(mediator), options, connect.WithInterceptors(apierror.Interceptor()))

	network.ConnectServe(ctx, "dhcp", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
