package api

import (
	"beanstack/api/networkmanager"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/shared/logging"
	"context"
	"fmt"
	"net"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, cfg config.Config) error {
	// if this function fails, the program stops anyways
	//goland:noinspection GoResourceLeak
	listener, err := net.Listen("unix", cfg.SocketPath)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	err = os.Chmod(cfg.SocketPath, 0777)
	if err != nil {
		return fmt.Errorf("setting permissions on socket: %w", err)
	}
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

	go func() {
		<-ctx.Done()
		logging.Logger.Info("stopping grpc server")
		grpcServer.GracefulStop()
	}()

	go func() {
		logging.Logger.Infof("grpc server started on unix:%s", cfg.SocketPath)
		err = grpcServer.Serve(listener)
		if err != nil {
			logging.Logger.Panicf("grpc server failed: %s", err)
		}
	}()

	return nil
}
