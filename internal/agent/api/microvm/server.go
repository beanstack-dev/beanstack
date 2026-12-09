package microvm

import (
	"beanstack/api/agent/microvm/microvmconnect"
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

	path, handler := microvmconnect.NewMicroVmServiceHandler(NewMicroVMServiceServer(), options)

	network.ConnectServe(ctx, "microvm", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
