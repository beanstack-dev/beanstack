package northbound

import (
	"beanstack/api/controlplane/northbound"
	"beanstack/internal/controlplane/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
)

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			interceptors.UnaryValidationInterceptor(),
			UnaryErrorInterceptor(),
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			interceptors.StreamValidationInterceptor(),
			StreamErrorInterceptor(),
		),
	)
	reflection.Register(grpcServer)

	northbound.RegisterClusterServiceServer(grpcServer, NewClusterServiceServer())
	northbound.RegisterInstanceServiceServer(grpcServer, NewInstanceServiceServer())
	northbound.RegisterVolumeServiceServer(grpcServer, NewVolumeServiceServer())
	northbound.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer())
	northbound.RegisterVipServiceServer(grpcServer, NewVipServiceServer())
	northbound.RegisterPoolServiceServer(grpcServer, NewPoolServiceServer())
	northbound.RegisterEventServiceServer(grpcServer, NewEventServiceServer())
	northbound.RegisterImagesServiceServer(grpcServer, NewImagesServiceServer(config.C.Images.StoragePath, config.C.Images.TempPath))

	network.GrpcServe(ctx, grpcServer, "northbound", listener)

	return nil
}
