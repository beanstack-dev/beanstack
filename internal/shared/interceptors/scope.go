package interceptors

import (
	"beanstack/internal/shared/logging"
	"context"

	"github.com/The127/ioc"
)

type scopeKey struct{}

func WithScope(ctx context.Context, scope *ioc.DependencyProvider) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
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
