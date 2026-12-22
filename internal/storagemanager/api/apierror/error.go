package apierror

import (
	"beanstack/internal/shared/interceptors"
	"beanstack/internal/storagemanager/models"
	"context"
	"errors"

	"connectrpc.com/connect"
)

type interceptor struct{}

func Interceptor() connect.Interceptor {
	return interceptor{}
}

func (interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		response, err := next(ctx, request)

		return response, Map(err)
	}
}

func (interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		err := next(ctx, conn)

		return Map(err)
	}
}

func Map(err error) error {
	switch {
	case err == nil:
		return nil

	case isHandlerConnectError(err):
		return err

	case errors.Is(err, models.ErrVolumeNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrVolumeNotFound)

	case errors.Is(err, models.ErrVolumeServiceUnavailable):
		return connect.NewError(connect.CodeUnavailable, models.ErrVolumeServiceUnavailable)

	default:
		return interceptors.InternalError(err)
	}
}

func isHandlerConnectError(err error) bool {
	_, ok := err.(*connect.Error) //nolint:errorlint // only a connect error the handler returned itself passes on, a wrapped one came from another service
	return ok
}
