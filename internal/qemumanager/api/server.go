package api

import (
	qemu "beanstack/api/qemumanager"
	"beanstack/internal/utils/logging"
	"context"
	"fmt"
	"net"

	"google.golang.org/grpc"
)

func StartGrpc(ctx context.Context, host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer()

	qemu.RegisterQemuServiceServer(grpcServer, NewQemuServiceServer())

	go func() {
		<-ctx.Done()
		logging.Logger.Info("stopping grpc server")
		grpcServer.GracefulStop()
	}()

	go func() {
		logging.Logger.Infof("grpc server started on %s", addr)
		err = grpcServer.Serve(listener)
		if err != nil {
			panic(fmt.Errorf("grpc server failed: %w", err))
		}
	}()

	return nil
}
