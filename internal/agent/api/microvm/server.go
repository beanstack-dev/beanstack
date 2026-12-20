package microvm

import (
	"beanstack/api/agent/microvm/microvmconnect"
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

	path, handler := microvmconnect.NewMicroVmServiceHandler(NewMicroVMServiceServer(dbFactory, reconciler, eventFanout), options)

	network.ConnectServe(ctx, "microvm", listener, network.ConnectHandler{Path: path, Handler: handler})

	return nil
}
