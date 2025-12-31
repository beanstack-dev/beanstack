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
			interceptors.UnaryLoggingInterceptor(),
		),
		grpc.ChainStreamInterceptor(
			interceptors.StreamLoggingInterceptor(),
		),
	)
	reflection.Register(grpcServer)

	networkmanager.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer(NetworkServiceOptions{
		BridgeAgentUnitNamePrefix:  cfg.BridgeAgentUnitNamePrefix,
		BridgeAgentUserNamePrefix:  cfg.BridgeAgentUserNamePrefix,
		BridgeAgentVethPrefix:      cfg.BridgeAgentVethPrefix,
		BridgeAgentNetnsPathPrefix: cfg.BridgeAgentNetnsPathPrefix,
		BridgePrefix:               cfg.BridgePrefix,
		VxlanPrefix:                cfg.VxlanPrefix,
		BridgeAgentPath:            cfg.BridgeAgentPath,
		VxlanSource:                cfg.VxlanSource,
		VxlanPort:                  cfg.VxlanPort,
		AgentAddresses:             cfg.AgentAddresses,
	}))

	network.GrpcServe(ctx, grpcServer, "network", listener)

	return nil
}
