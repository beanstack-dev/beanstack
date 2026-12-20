package dhcp

import (
	"beanstack/api/agent/dhcp/dhcpconnect"
	"beanstack/internal/agent/db"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, dbFactory db.Factory, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := dhcpconnect.NewDhcpServiceHandler(NewDhcpServiceServer(dbFactory), options)

	network.ConnectServe(ctx, "dhcp", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
