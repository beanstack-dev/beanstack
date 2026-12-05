package network

import (
	"beanstack/internal/shared/logging"
	"context"
	"net"

	"google.golang.org/grpc"
)

func GrpcServe(ctx context.Context, server *grpc.Server, name string, listener net.Listener) {
	go func() {
		<-ctx.Done()
		logging.FromContext(ctx).Infof("stopping %s server", name)
		server.GracefulStop()
	}()

	go func() {
		logging.FromContext(ctx).Infof("%s server started on %s://%s", name, listener.Addr().Network(), listener.Addr().String())

		err := server.Serve(listener)
		if err != nil {
			logging.FromContext(ctx).Panicf("management server failed: %s", err)
		}
	}()
}
