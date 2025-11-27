package api

import (
	"beanstack/internal/agent/api/proto"
	"context"
	"fmt"
	"net"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
)

func StartGrpc(ctx context.Context, dp *ioc.DependencyProvider, host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("starting listener: %w", err)
	}

	grpcServer := grpc.NewServer()

	proto.RegisterInstanceServiceServer(grpcServer, NewInstanceServiceServer())

	go func() {
		<-ctx.Done()
		grpcServer.GracefulStop()
	}()

	go func() {
		err = grpcServer.Serve(listener)
		if err != nil {
			panic(fmt.Errorf("grpc server failed: %w", err))
		}
	}()

	return nil
}
