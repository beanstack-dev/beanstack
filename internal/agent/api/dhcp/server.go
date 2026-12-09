package dhcp

import (
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
)

func StartConnect(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	options, err := interceptors.ScopedConnectHandlerOptions(dp, interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := dhcpconnect.NewDhcpServiceHandler(NewDhcpServiceServer(), options)

	network.ConnectServe(ctx, "dhcp", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
