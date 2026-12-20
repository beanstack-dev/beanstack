package apierror

import (
	"beanstack/internal/agent/models"
	"beanstack/internal/shared/interceptors"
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

	case errors.Is(err, models.ErrVMNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrVMNotFound)

	case errors.Is(err, models.ErrMicroVMNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrMicroVMNotFound)

	case errors.Is(err, models.ErrContainerNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrContainerNotFound)

	case errors.Is(err, models.ErrNetworkNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrNetworkNotFound)

	case errors.Is(err, models.ErrNetworkAdapterNotFound):
		return connect.NewError(connect.CodeNotFound, models.ErrNetworkAdapterNotFound)

	case errors.Is(err, models.ErrVMIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrVMIDTaken)

	case errors.Is(err, models.ErrMicroVMIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrMicroVMIDTaken)

	case errors.Is(err, models.ErrContainerIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrContainerIDTaken)

	case errors.Is(err, models.ErrNetworkIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNetworkIDTaken)

	case errors.Is(err, models.ErrNetworkAdapterIDTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNetworkAdapterIDTaken)

	case errors.Is(err, models.ErrNetworkAdapterKeyTaken):
		return connect.NewError(connect.CodeAlreadyExists, models.ErrNetworkAdapterKeyTaken)

	case errors.Is(err, models.ErrNetworkListedTwice):
		return connect.NewError(connect.CodeInvalidArgument, models.ErrNetworkListedTwice)

	case errors.Is(err, models.ErrVMInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrVMInUse)

	case errors.Is(err, models.ErrMicroVMInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrMicroVMInUse)

	case errors.Is(err, models.ErrContainerInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrContainerInUse)

	case errors.Is(err, models.ErrNetworkInUse):
		return connect.NewError(connect.CodeFailedPrecondition, models.ErrNetworkInUse)

	case errors.Is(err, models.ErrContainerUIDRangeBlockContended):
		return connect.NewError(connect.CodeAborted, models.ErrContainerUIDRangeBlockContended)

	case errors.Is(err, models.ErrConcurrentUpdate):
		return connect.NewError(connect.CodeAborted, models.ErrConcurrentUpdate)

	case errors.Is(err, models.ErrManagerUnavailable):
		return connect.NewError(connect.CodeUnavailable, models.ErrManagerUnavailable)

	default:
		return interceptors.InternalError(err)
	}
}

func isHandlerConnectError(err error) bool {
	_, ok := err.(*connect.Error) //nolint:errorlint // only a connect error the handler returned itself passes on, a wrapped one came from another service
	return ok
}
