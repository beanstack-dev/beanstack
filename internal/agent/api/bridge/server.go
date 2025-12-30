package bridge

import (
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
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
