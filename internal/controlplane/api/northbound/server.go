package northbound

import (
	"beanstack/api/controlplane/northbound"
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
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			UnaryErrorInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			StreamErrorInterceptor(),
			grpcprometheus.StreamServerInterceptor,
		),
	)
	reflection.Register(grpcServer)
	grpcprometheus.Register(grpcServer)
	grpcprometheus.EnableHandlingTimeHistogram()

	northbound.RegisterClusterServiceServer(grpcServer, NewClusterServiceServer())
	northbound.RegisterInstanceServiceServer(grpcServer, NewInstanceServiceServer())
	northbound.RegisterVolumeServiceServer(grpcServer, NewVolumeServiceServer())
	northbound.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer())
	northbound.RegisterEventServiceServer(grpcServer, NewEventServiceServer())

	network.GrpcServe(ctx, grpcServer, "northbound", listener)

	return nil
}
