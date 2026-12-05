package interceptors

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/violations"
	"context"
	"errors"
	"fmt"
	"net/http"

	"connectrpc.com/connect"
	"connectrpc.com/otelconnect"
	"github.com/google/uuid"
)

func ConnectHandlerOptions() (connect.HandlerOption, error) {
	telemetry, err := otelconnect.NewInterceptor()
	if err != nil {
		return nil, fmt.Errorf("creating opentelemetry interceptor: %w", err)
	}

	options := connect.WithHandlerOptions(
		connect.WithRecover(recoverPanic),
		connect.WithInterceptors(
			telemetry,
			connectLoggingInterceptor{},
			connectValidationInterceptor{},
		),
	)

	return options, nil
}

func recoverPanic(ctx context.Context, spec connect.Spec, _ http.Header, recovered any) error {
	logging.FromContext(ctx).Errorf("panic recovered in %s: %v", spec.Procedure, recovered)

	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

type connectLoggingInterceptor struct{}

func (connectLoggingInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		procedure := request.Spec().Procedure
		logger := logging.Logger.With("procedure", procedure, "request_id", uuid.NewString())
		ctx = logging.WithLogger(ctx, logger)

		logger.Debugf("CALL %s: %+v", procedure, request.Any())

		response, err := next(ctx, request)
		if err != nil {
			logger.Errorf("CALL %s FAILED: %s", procedure, err)
		}

		return response, err
	}
}

func (connectLoggingInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (connectLoggingInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		procedure := conn.Spec().Procedure
		logger := logging.Logger.With("procedure", procedure, "request_id", uuid.NewString())
		ctx = logging.WithLogger(ctx, logger)

		logger.Debugf("STREAM %s", procedure)

		err := next(ctx, conn)
		if err != nil {
			logger.Errorf("STREAM %s FAILED: %s", procedure, err)
		}

		return err
	}
}

type connectValidationInterceptor struct{}

func (connectValidationInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		err := validate(request.Any())
		if err != nil {
			return nil, err
		}

		return next(ctx, request)
	}
}

func (connectValidationInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (connectValidationInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		return next(ctx, &validatingHandlerConn{StreamingHandlerConn: conn})
	}
}

type validatingHandlerConn struct {
	connect.StreamingHandlerConn
}

func (c *validatingHandlerConn) Receive(message any) error {
	err := c.StreamingHandlerConn.Receive(message)
	if err != nil {
		return err
	}

	return validate(message)
}

func validate(message any) error {
	v, ok := message.(validatable)
	if !ok {
		return nil
	}

	err := v.Validate()
	if err != nil {
		return connectValidationError(err)
	}

	return nil
}

func connectValidationError(err error) *connect.Error {
	var violationsErr *violations.Error
	if !errors.As(err, &violationsErr) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}

	connectErr := connect.NewError(connect.CodeInvalidArgument, errors.New("invalid request"))

	detail, detailErr := connect.NewErrorDetail(violationsErr.BadRequest())
	if detailErr != nil {
		return connectErr
	}

	connectErr.AddDetail(detail)

	return connectErr
}
