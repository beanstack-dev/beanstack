package api

import (
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"net"

	proto "beanstack/api/agent"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer()
	reflection.Register(grpcServer)

	proto.RegisterInstanceServiceServer(grpcServer, NewInstanceServiceServer())
	proto.RegisterNodeServiceServer(grpcServer, NewNodeServiceServer())

	go func() {
		<-ctx.Done()
		logging.Logger.Info("stopping grpc server")
		grpcServer.GracefulStop()
	}()

	go func() {
		logging.Logger.Infof("grpc server started on %s", addr)
		err = grpcServer.Serve(listener)
		if err != nil {
			panic(fmt.Errorf("grpc server failed: %w", err))
		}
	}()

	return nil
}
