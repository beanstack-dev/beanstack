package api

import (
	"beanstack/api/qemumanager/qemumanagerconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := qemumanagerconnect.NewQemuServiceHandler(NewQemuServiceServer(), options)

	network.ConnectServe(ctx, "qemu", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
