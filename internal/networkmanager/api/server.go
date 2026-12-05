package api

import (
	"beanstack/api/networkmanager"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/utils/network"
	"context"
	"fmt"
	"net"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, listener net.Listener, cfg config.Config) error {
	if cfg.CreateParentInterface {
		err := ensureParentInterface(cfg.ParentInterface)
		if err != nil {
			return fmt.Errorf("ensuring parent interface: %w", err)
		}
	}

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

	networkmanager.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer(NetworkServiceOptions{
		Parent:                   cfg.ParentInterface,
		DhcpClientExecutablePath: cfg.DhcpClientExecutablePath,
		MetadataIpv4Address:      cfg.MetadataIpv4Address,
		MetadataIpv6Address:      cfg.MetadataIpv6Address,
	}))

	network.GrpcServe(ctx, grpcServer, "network", listener)

	return nil
}
