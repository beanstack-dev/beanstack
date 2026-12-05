package interceptors

import (
	"beanstack/internal/shared/logging"
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc"
)

func UnaryLoggingInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		logger := logging.Logger.With("grpc_method", info.FullMethod, "request_id", uuid.NewString())
		ctx = logging.WithLogger(ctx, logger)

		logger.Debugf("GRPC CALL %s: %+v", info.FullMethod, req)

		resp, err = handler(ctx, req)
		if err != nil {
			logger.Errorf("GRPC CALL %s FAILED: %s", info.FullMethod, err)
		}

		return resp, err
	}
}

func StreamLoggingInterceptor() grpc.StreamServerInterceptor {
	return func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		logger := logging.Logger.With("grpc_method", info.FullMethod, "request_id", uuid.NewString())
		ctx := logging.WithLogger(stream.Context(), logger)
		wrapped := &scopedServerStream{ServerStream: stream, ctx: ctx}

		logger.Debugf("GRPC STREAM CALL %s", info.FullMethod)

		err = handler(srv, wrapped)
		if err != nil {
			logger.Errorf("GRPC STREAM CALL %s FAILED: %s", info.FullMethod, err)
		}

		return err
	}
}
