package api

import (
	microvm "beanstack/api/firecrackermanager"
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils/network"
	"context"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener) error {
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
			logging.Logger.Debugf("GRPC CALL %s", info.FullMethod)

			resp, err = handler(ctx, req)
			if err != nil {
				logging.Logger.Errorf("GRPC CALL %s FAILED: %s", info.FullMethod, err)
			}

			return resp, err
		}),
	)
	reflection.Register(grpcServer)

	microvm.RegisterFirecrackerServiceServer(grpcServer, NewFirecrackerServiceServer())

	network.GrpcServe(ctx, grpcServer, "firecracker", listener)

	return nil
}
