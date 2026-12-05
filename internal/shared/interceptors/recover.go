package interceptors

import (
	"beanstack/internal/shared/logging"
	"context"
	"fmt"

	"google.golang.org/grpc"
)

func UnaryRecoverInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		defer func() {
			r := recover()
			if r != nil {
				logging.FromContext(ctx).Errorf("panic recovered in %s: %v", info.FullMethod, r)

				castErr, ok := r.(error)
				if ok {
					err = castErr
				} else {
					err = fmt.Errorf("%v", r)
				}
			}
		}()

		resp, err = handler(ctx, req)

		return
	}
}

func StreamRecoverInterceptor() grpc.StreamServerInterceptor {
	return func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		defer func() {
			r := recover()
			if r != nil {
				logging.Logger.Errorf("panic recovered in %s: %v", info.FullMethod, r)

				castErr, ok := r.(error)
				if ok {
					err = castErr
				} else {
					err = fmt.Errorf("%v", r)
				}
			}
		}()

		err = handler(srv, stream)

		return
	}
}
