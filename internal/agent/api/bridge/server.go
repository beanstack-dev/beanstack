package bridge

import (
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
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

func Foo() {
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
}

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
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

	network.GrpcServe(ctx, grpcServer, "bridge", listener)

	return nil
}
