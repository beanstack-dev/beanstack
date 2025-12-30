package bridge

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"context"
	"fmt"
	"net"
	"os"

	proto "beanstack/api/agent/bridge"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
)

const scopeKey = "scope"

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, unixSocketPath string) error {
	// if this function fails, the program stops anyways
	//goland:noinspection GoResourceLeak
	listener, err := net.Listen("unix", unixSocketPath)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	err = os.Chmod(unixSocketPath, 0777)
	if err != nil {
		return fmt.Errorf("setting permissions on socket: %w", err)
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

	proto.RegisterDnsServiceServer(grpcServer, NewQemuServiceServer())
	proto.RegisterDhcpServiceServer(grpcServer, NewDhcpServiceServer())
	proto.RegisterMetadataServiceServer(grpcServer, NewMetadataServiceServer())

	go func() {
		<-ctx.Done()
		logging.Logger.Info("stopping grpc server")
		grpcServer.GracefulStop()
	}()

	go func() {
		logging.Logger.Infof("grpc server started on unix:%s", unixSocketPath)
		err = grpcServer.Serve(listener)
		if err != nil {
			logging.Logger.Panicf("grpc server failed: %s", err)
		}
	}()

	return nil
}
