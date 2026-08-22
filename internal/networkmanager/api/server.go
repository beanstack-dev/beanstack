package api

import (
	"beanstack/api/networkmanager"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, cfg config.Config) error {
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryValidationInterceptor(),
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamValidationInterceptor(),
		),
	)
	reflection.Register(grpcServer)

	networkmanager.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer(NetworkServiceOptions{
		Parent: cfg.ParentInterface,
	}))

	network.GrpcServe(ctx, grpcServer, "network", listener)

	return nil
}
