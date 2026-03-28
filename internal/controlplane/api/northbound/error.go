package northbound

import (
	"beanstack/internal/controlplane/repositories"
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func UnaryErrorInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		resp, err = handler(ctx, req)
		err = mapErr(err)
		return
	}
}

func StreamErrorInterceptor() grpc.StreamServerInterceptor {
	return func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		err = handler(srv, stream)
		err = mapErr(err)
		return
	}
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, repositories.ErrInstanceReconciliationStateNotFound):
		return status.Errorf(codes.NotFound, "instance reconciliation state not found")

	case errors.Is(err, repositories.ErrInstanceNotFound):
		return status.Errorf(codes.NotFound, "instance not found")

	case errors.Is(err, repositories.ErrNetworkAdapterNotFound):
		return status.Errorf(codes.NotFound, "network adapter not found")

	case errors.Is(err, repositories.ErrNetworkNotFound):
		return status.Errorf(codes.NotFound, "network not found")

	case errors.Is(err, repositories.ErrNodeNotFound):
		return status.Errorf(codes.NotFound, "node not found")

	case errors.Is(err, repositories.ErrVniNotFound):
		return status.Errorf(codes.NotFound, "VNI not found")

	case errors.Is(err, repositories.ErrVolumeNotFound):
		return status.Errorf(codes.NotFound, "volume not found")

	default:
		return err
	}
}
