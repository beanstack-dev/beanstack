package api

import (
	"beanstack/api/volumeservice"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	volumemgr "beanstack/internal/volumeservice/manager"
	"context"
	"net"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, manager volumemgr.Manager) error {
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

	volumeservice.RegisterVolumeServiceServer(grpcServer, NewVolumeServiceServer(manager))

	network.GrpcServe(ctx, grpcServer, "volume", listener)

	return nil
}
