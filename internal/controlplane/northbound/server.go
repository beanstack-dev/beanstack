package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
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
			logging.Logger.Debugf("GRPC CALL %s", info.FullMethod)

			scope := dp.NewScope()
			defer utils.PanicOnError(scope.Close)

			ctx = context.WithValue(ctx, scopeKey, scope)

			resp, err = grpcprometheus.UnaryServerInterceptor(ctx, req, info, handler)
			if err != nil {
				logging.Logger.Errorf("GRPC CALL %s FAILED: %s", info.FullMethod, err)
			}

			return resp, err
		}),
		grpc.StreamInterceptor(func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			logging.Logger.Debugf("GRPC STREAM CALL %s", info.FullMethod)

			scope := dp.NewScope()
			defer utils.PanicOnError(scope.Close)

			ctx = context.WithValue(stream.Context(), scopeKey, scope)

			err = grpcprometheus.StreamServerInterceptor(ctx, stream, info, handler)
			if err != nil {
				logging.Logger.Errorf("GRPC STREAM CALL %s FAILED: %s", info.FullMethod, err)
			}

			return err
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
