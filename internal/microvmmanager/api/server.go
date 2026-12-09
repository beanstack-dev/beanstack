package api

import (
	"beanstack/api/microvmmanager/microvmmanagerconnect"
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

	path, handler := microvmmanagerconnect.NewMicroVmServiceHandler(NewMicroVMServiceServer(), options)

	network.ConnectServe(ctx, "microvm", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
