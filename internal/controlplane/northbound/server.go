package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/utils"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
)

const scopeKey = "scope"

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
			scope := dp.NewScope()
			defer utils.PanicOnError(scope.Close)

			ctx = context.WithValue(ctx, scopeKey, scope)

			return grpcprometheus.UnaryServerInterceptor(ctx, req, info, handler)
		}),
		grpc.StreamInterceptor(func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			scope := dp.NewScope()
			defer utils.PanicOnError(scope.Close)

			ctx = context.WithValue(stream.Context(), scopeKey, scope)

			return grpcprometheus.StreamServerInterceptor(ctx, stream, info, handler)
		}),
	)
	reflection.Register(grpcServer)
	grpcprometheus.Register(grpcServer)
	grpcprometheus.EnableHandlingTimeHistogram()

	northbound.RegisterClusterServiceServer(grpcServer, NewClusterServiceServer())
	northbound.RegisterInstanceServiceServer(grpcServer, NewInstanceServiceServer())
	northbound.RegisterVolumeServiceServer(grpcServer, NewVolumeServiceServer())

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
