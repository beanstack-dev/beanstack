package api

import (
	"beanstack/api/storagemanager"
	"beanstack/internal/shared/interceptors"
	storagemgr "beanstack/internal/storagemanager/manager"
	"beanstack/internal/utils/network"
	"context"
	"net"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, manager storagemgr.Manager) error {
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

	storagemanager.RegisterStorageServiceServer(grpcServer, NewStorageServiceServer(manager))

	network.GrpcServe(ctx, grpcServer, "storage", listener)

	return nil
}
