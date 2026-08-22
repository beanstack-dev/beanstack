package interceptors

import (
	"beanstack/internal/shared/logging"
	"context"

	"google.golang.org/grpc"
)

func UnaryLoggingInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		logging.FromContext(ctx).Debugf("GRPC CALL %s: %+v", info.FullMethod, req)
		resp, err = handler(ctx, req)
		if err != nil {
			logging.FromContext(ctx).Errorf("GRPC CALL %s FAILED: %s", info.FullMethod, err)
		}
		return resp, err
	}
}

func StreamLoggingInterceptor() grpc.StreamServerInterceptor {
	return func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		logging.Logger.Debugf("GRPC STREAM CALL %s", info.FullMethod)
		err = handler(srv, stream)
		if err != nil {
			logging.Logger.Errorf("GRPC STREAM CALL %s FAILED: %s", info.FullMethod, err)
		}
		return err
	}
}
