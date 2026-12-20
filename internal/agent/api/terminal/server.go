package terminal

import (
	"beanstack/api/agent/terminal/terminalconnect"
	"beanstack/internal/agent/services"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, terminalService services.TerminalService, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := terminalconnect.NewTerminalServiceHandler(NewTerminalServiceServer(terminalService), options)

	network.ConnectServe(ctx, "terminal", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
