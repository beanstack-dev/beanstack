package qemu

import (
	"beanstack/api/agent/qemu/qemuconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, mediator mediatr.Mediator, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := qemuconnect.NewQemuServiceHandler(NewQemuServiceServer(mediator), options)

	network.ConnectServe(ctx, "qemu", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
