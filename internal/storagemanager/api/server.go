package api

import (
	"beanstack/api/storagemanager/storagemanagerconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"github.com/The127/mediatr"
)

func StartConnect(ctx context.Context, listener net.Listener, mediator mediatr.Mediator) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := storagemanagerconnect.NewStorageServiceHandler(NewStorageServiceServer(mediator), options)

	network.ConnectServe(ctx, "storage", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
