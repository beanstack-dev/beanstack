package api

import (
	"beanstack/api/storagemanager/storagemanagerconnect"
	"beanstack/internal/shared/interceptors"
	storagemgr "beanstack/internal/storagemanager/manager"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, listener net.Listener, manager storagemgr.Manager) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := storagemanagerconnect.NewStorageServiceHandler(NewStorageServiceServer(manager), options)

	network.ConnectServe(ctx, "storage", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
