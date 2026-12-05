package management

import (
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"net"

	proto "beanstack/api/agent/management"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
)

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			interceptors.UnaryValidationInterceptor(),
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			interceptors.StreamValidationInterceptor(),
		),
		grpc.Creds(credentials.NewTLS(tlsConfigProvider.ServerConfig())),
	)
	reflection.Register(grpcServer)

	proto.RegisterContainerServiceServer(grpcServer, NewContainerServiceServer())
	proto.RegisterMicroVmServiceServer(grpcServer, NewMicroVmServiceServer())
	proto.RegisterVmServiceServer(grpcServer, NewVmServiceServer())
	proto.RegisterNodeServiceServer(grpcServer, NewNodeServiceServer())
	proto.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer())
	proto.RegisterVolumeServiceServer(grpcServer, NewVolumeServiceServer())
	proto.RegisterEventServiceServer(grpcServer, NewEventServiceServer())

	network.GrpcServe(ctx, grpcServer, "management", listener)

	return nil
}
