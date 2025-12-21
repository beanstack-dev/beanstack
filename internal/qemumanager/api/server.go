package api

import (
	qemu "beanstack/api/qemumanager"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"net"

	"google.golang.org/grpc"
)

func StartGrpc(ctx context.Context, unixSocketPath string) error {
	listener, err := net.Listen("unix", unixSocketPath)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer()

	qemu.RegisterQemuManagerServer(grpcServer, NewQemuManagerServer())

	go func() {
		<-ctx.Done()
		logging.Logger.Info("stopping grpc server")
		grpcServer.GracefulStop()
	}()

	go func() {
		logging.Logger.Infof("grpc server started on unix:%s", unixSocketPath)
		err = grpcServer.Serve(listener)
		if err != nil {
			panic(fmt.Errorf("grpc server failed: %w", err))
		}
	}()

	return nil
}
