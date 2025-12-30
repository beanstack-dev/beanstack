package management

import (
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"

	proto "beanstack/api/agent/management"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
)

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			grpcprometheus.StreamServerInterceptor,
		),
	)
	reflection.Register(grpcServer)
	grpcprometheus.Register(grpcServer)
	grpcprometheus.EnableHandlingTimeHistogram()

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
			logging.Logger.Panicf("grpc server failed: %s", err)
		}
	}()

	return nil
}
