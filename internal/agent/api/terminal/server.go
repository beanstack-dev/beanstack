package terminal

import (
	"beanstack/api/agent/terminal/terminalconnect"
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

	path, handler := terminalconnect.NewTerminalServiceHandler(NewTerminalServiceServer(), options)

	network.ConnectServe(ctx, "terminal", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
