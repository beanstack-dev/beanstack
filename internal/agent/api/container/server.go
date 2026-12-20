package container

import (
	"beanstack/api/agent/container/containerconnect"
	protoTypes "beanstack/api/types"
	"beanstack/internal/agent/db"
	"beanstack/internal/agent/reconciler"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"codeberg.org/gwenya/go-fanout"
)

func StartConnect(ctx context.Context, dbFactory db.Factory, reconciler reconciler.Reconciler, eventFanout fanout.Fanout[*protoTypes.Event], listener net.Listener) error {
	options, err := interceptors.ConnectHandlerOptions(interceptors.InternalCallers)
	if err != nil {
		return fmt.Errorf("building handler options: %w", err)
	}

	path, handler := containerconnect.NewContainerServiceHandler(NewContainerServiceServer(dbFactory, reconciler, eventFanout), options)

	network.ConnectServe(ctx, "container", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
