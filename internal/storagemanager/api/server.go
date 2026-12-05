package api

import (
	"beanstack/api/storagemanager"
	"beanstack/internal/shared/interceptors"
	storagemgr "beanstack/internal/storagemanager/manager"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, manager storagemgr.Manager) error {
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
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

	storagemanager.RegisterStorageServiceServer(grpcServer, NewStorageServiceServer(manager))

	network.GrpcServe(ctx, grpcServer, "storage", listener)

	return nil
}
