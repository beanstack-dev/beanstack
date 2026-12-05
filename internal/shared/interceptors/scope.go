package interceptors

import (
	"beanstack/internal/shared/logging"
	"context"

	"github.com/The127/ioc"
	"google.golang.org/grpc"
)

type scopeKey struct{}

func WithScope(ctx context.Context, scope *ioc.DependencyProvider) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

func UnaryScopeInterceptor(dp *ioc.DependencyProvider) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		scope := dp.NewScope()
		defer logging.CloseAndLog(ctx, scope, "dependency scope")

		ctx = WithScope(ctx, scope)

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
		defer logging.CloseAndLog(stream.Context(), scope, "dependency scope")

		ctx := WithScope(stream.Context(), scope)
		wrapped := &scopedServerStream{
			ServerStream: stream,
			ctx:          ctx,
		}

		return handler(srv, wrapped)
	}
}

func GetScope(ctx context.Context) *ioc.DependencyProvider {
	providerRaw := ctx.Value(scopeKey{})
	if providerRaw == nil {
		logging.FromContext(ctx).Panic("scope not found")
	}

	provider, ok := providerRaw.(*ioc.DependencyProvider)
	if !ok {
		logging.FromContext(ctx).Panic("invalid scope type")
	}

	return provider
}
