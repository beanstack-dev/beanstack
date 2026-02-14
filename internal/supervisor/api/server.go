package api

import (
	"beanstack/api/supervisor"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/supervisor/config"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"github.com/The127/ioc"
	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, dp *ioc.DependencyProvider, bootstrapDone chan struct{}) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryScopeInterceptor(dp),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamScopeInterceptor(dp),
			grpcprometheus.StreamServerInterceptor,
		),
		grpc.Creds(credentials.NewTLS(tlsConfigProvider.ServerConfig())),
	)
	reflection.Register(grpcServer)

	if bootstrapDone != nil {
		supervisor.RegisterBootstrapServiceServer(grpcServer, NewBootstrapServiceServer(config.C.NodeConfigPath, bootstrapDone))
	} else {
		supervisor.RegisterSupervisorServiceServer(grpcServer, NewSupervisorServiceServer())
	}

	network.GrpcServe(ctx, grpcServer, "supervisor", listener)

	return nil
}
