package api

import (
	"beanstack/api/volumeservice"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	volumemgr "beanstack/internal/volumeservice/manager"
	"context"
	"net"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, manager volumemgr.Manager) error {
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

	volumeservice.RegisterStorageServiceServer(grpcServer, NewStorageServiceServer(manager))

	network.GrpcServe(ctx, grpcServer, "storage", listener)

	return nil
}
