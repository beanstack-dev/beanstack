package identity

import "context"

type interfaceIndexKey struct{}

func WithInterfaceIndex(ctx context.Context, interfaceIndex uint32) context.Context {
	return context.WithValue(ctx, interfaceIndexKey{}, interfaceIndex)
}

func InterfaceIndex(ctx context.Context) uint32 {
	return ctx.Value(interfaceIndexKey{}).(uint32)
}
