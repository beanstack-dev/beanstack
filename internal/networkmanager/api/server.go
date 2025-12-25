package api

import (
	qemu "beanstack/api/networkmanager"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"net"
	"os"

	"google.golang.org/grpc"
)

func StartGrpc(ctx context.Context, unixSocketPath string) error {
	// if this function fails, the program stops anyways
	//goland:noinspection GoResourceLeak
	listener, err := net.Listen("unix", unixSocketPath)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	err = os.Chmod(unixSocketPath, 0777)
	if err != nil {
		return fmt.Errorf("setting permissions on socket: %w", err)
	}

	grpcServer := grpc.NewServer()

	qemu.RegisterNetworkServiceServer(grpcServer, NewNetworkServiceServer())

	go func() {
		<-ctx.Done()
		logging.Logger.Info("stopping grpc server")
		grpcServer.GracefulStop()
	}()

	go func() {
		logging.Logger.Infof("grpc server started on unix:%s", unixSocketPath)
		err = grpcServer.Serve(listener)
		if err != nil {
			logging.Logger.Panicf("grpc server failed: %s", err)
		}
	}()

	return nil
}
