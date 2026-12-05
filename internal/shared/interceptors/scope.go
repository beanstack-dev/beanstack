package interceptors

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/utils"
	"context"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
)

const scopeKey = "scope"

func UnaryScopeInterceptor(dp *ioc.DependencyProvider) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		scope := dp.NewScope()
		defer utils.PanicOnError(scope.Close)

		ctx = context.WithValue(ctx, scopeKey, scope)

		return handler(ctx, req)
	}
}

type scopedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *scopedServerStream) Context() context.Context {
	return s.ctx
}

func StreamScopeInterceptor(dp *ioc.DependencyProvider) grpc.StreamServerInterceptor {
	return func(srv interface{}, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		scope := dp.NewScope()
		defer utils.PanicOnError(scope.Close)

		ctx := context.WithValue(stream.Context(), scopeKey, scope)
		wrapped := &scopedServerStream{
			ServerStream: stream,
			ctx:          ctx,
		}

		return handler(srv, wrapped)
	}
}

func GetScope(ctx context.Context) *ioc.DependencyProvider {
	providerRaw := ctx.Value(scopeKey)
	if providerRaw == nil {
		logging.FromContext(ctx).Panic("scope not found")
	}

	provider, ok := providerRaw.(*ioc.DependencyProvider)
	if !ok {
		logging.FromContext(ctx).Panic("invalid scope type")
	}

	return provider
}
