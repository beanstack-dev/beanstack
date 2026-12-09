package api

import (
	"beanstack/api/volumeservice/volumeserviceconnect"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	volumemgr "beanstack/internal/volumeservice/manager"
	"context"
	"fmt"
	"net"
)

func StartConnect(ctx context.Context, listener net.Listener, manager volumemgr.Manager) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := volumeserviceconnect.NewVolumeServiceHandler(NewVolumeServiceServer(manager), options)

	network.ConnectServe(ctx, "volume", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
