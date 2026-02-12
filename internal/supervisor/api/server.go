package api

import (
	"beanstack/api/supervisor"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"net"

	grpcprometheus "github.com/grpc-ecosystem/go-grpc-prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, bootstrapDone chan struct{}) error {
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.UnaryRecoverInterceptor(),
			interceptors.UnaryLoggingInterceptor(),
			grpcprometheus.UnaryServerInterceptor,
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamRecoverInterceptor(),
			interceptors.StreamLoggingInterceptor(),
			grpcprometheus.StreamServerInterceptor,
		),
	)
	reflection.Register(grpcServer)

	if bootstrapDone != nil {
		supervisor.RegisterBootstrapServiceServer(grpcServer, NewBootstrapServiceServer(bootstrapDone))
	} else {
		supervisor.RegisterSupervisorServiceServer(grpcServer, NewSupervisorServiceServer())
	}

	network.GrpcServe(ctx, grpcServer, "supervisor", listener)

	return nil
}
