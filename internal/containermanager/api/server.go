package api

import (
	"beanstack/api/containermanager/containermanagerconnect"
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

	path, handler := containermanagerconnect.NewContainerServiceHandler(NewContainerServiceServer(), options)

	network.ConnectServe(ctx, "container", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
