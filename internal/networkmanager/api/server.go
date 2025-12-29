package api

import (
	"beanstack/api/networkmanager"
	"beanstack/internal/networkmanager/config"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func StartGrpc(ctx context.Context, cfg config.Config) error {
	// if this function fails, the program stops anyways
	//goland:noinspection GoResourceLeak
	//listener, err := net.Listen("unix", unixSocketPath)
	//if err != nil {
	//	return fmt.Errorf("starting listener: %w", err)
	//}
	//
	//err = os.Chmod(unixSocketPath, 0777)
	//if err != nil {
	//	return fmt.Errorf("setting permissions on socket: %w", err)
	//}

	listener, err := net.Listen("tcp", "0.0.0.0:9999")
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
			logging.Logger.Debugf("GRPC CALL %s", info.FullMethod)
			return handler(ctx, req)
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
