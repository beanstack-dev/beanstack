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

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
)

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, listener net.Listener) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			interceptors.UnaryValidationInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			interceptors.StreamValidationInterceptor(),
			grpcprometheus.StreamServerInterceptor,
		),
		grpc.Creds(credentials.NewTLS(tlsConfigProvider.ServerConfig())),
	)
	reflection.Register(grpcServer)
	grpcprometheus.Register(grpcServer)
	grpcprometheus.EnableHandlingTimeHistogram()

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
