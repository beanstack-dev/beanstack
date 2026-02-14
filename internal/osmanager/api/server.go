package api

import (
	"beanstack/api/osmanager"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/shared/tlsConfig"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"github.com/The127/ioc"
	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, dp *ioc.DependencyProvider) error {
	tlsConfigProvider := ioc.GetDependency[tlsConfig.Provider](dp)

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			grpcprometheus.StreamServerInterceptor,
			grpcprometheus.StreamServerInterceptor,
		),
		grpc.Creds(credentials.NewTLS(tlsConfigProvider.ServerConfig())),
	)
	reflection.Register(grpcServer)
	grpcprometheus.Register(grpcServer)
	grpcprometheus.EnableHandlingTimeHistogram()

	osmanager.RegisterOsServiceServer(grpcServer, NewOsServiceServer())
	osmanager.RegisterMachineServiceServer(grpcServer, NewMachineServiceServer())

	network.GrpcServe(ctx, grpcServer, "os-manager", listener)

	return nil
}
