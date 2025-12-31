package bridge

import (
	proto "beanstack/api/agent/bridge"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
)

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
