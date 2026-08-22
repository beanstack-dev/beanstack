package api

import (
	qemu "beanstack/api/containermanager"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"net"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener) error {
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			interceptors.UnaryValidationInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			interceptors.StreamValidationInterceptor(),
			grpcprometheus.StreamServerInterceptor,
		),
	)
	reflection.Register(grpcServer)

	qemu.RegisterContainerServiceServer(grpcServer, NewContainerServiceServer())

	network.GrpcServe(ctx, grpcServer, "container", listener)

	return nil
}
