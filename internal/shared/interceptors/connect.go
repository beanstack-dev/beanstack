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
	"github.com/The127/ioc"
	"github.com/google/uuid"
)

type Callers int

const (
	InternalCallers Callers = iota
	ExternalCallers
)

func ConnectHandlerOptions(callers Callers) (connect.HandlerOption, error) {
	return connectHandlerOptions(
		callers,
		connectLoggingInterceptor{},
		connectValidationInterceptor{},
	)
}

func ScopedConnectHandlerOptions(dp *ioc.DependencyProvider, callers Callers) (connect.HandlerOption, error) {
	return connectHandlerOptions(
		callers,
		connectLoggingInterceptor{},
		connectScopeInterceptor{dp: dp},
		connectValidationInterceptor{},
	)
}

func telemetryOptions(callers Callers) ([]otelconnect.Option, error) {
	switch callers {
	case InternalCallers:
		return []otelconnect.Option{otelconnect.WithTrustRemote()}, nil
	case ExternalCallers:
		return nil, nil
	default:
		return nil, fmt.Errorf("unknown callers: %d", callers)
	}
}

func connectHandlerOptions(callers Callers, inner ...connect.Interceptor) (connect.HandlerOption, error) {
	traceOptions, err := telemetryOptions(callers)
	if err != nil {
		return nil, err
	}

	telemetry, err := otelconnect.NewInterceptor(traceOptions...)
	if err != nil {
		return nil, fmt.Errorf("creating opentelemetry interceptor: %w", err)
	}

	handlerOptions := []connect.HandlerOption{
		connect.WithRecover(recoverPanic),
		connect.WithInterceptors(append([]connect.Interceptor{telemetry}, inner...)...),
	}
	for _, codec := range strictJSONCodecs() {
		handlerOptions = append(handlerOptions, connect.WithCodec(codec))
	}

	options := connect.WithHandlerOptions(handlerOptions...)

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
		logger := logging.WithSpan(ctx, logging.Logger.With("procedure", procedure, "request_id", uuid.NewString()))
		ctx = logging.WithLogger(ctx, logger)

		logger.Debugf("CALL %s: %+v", procedure, request.Any())

		response, err := next(ctx, request)
		if err != nil {
			logger.Errorf("CALL %s FAILED: %s", procedure, failureDescription(err))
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
		logger := logging.WithSpan(ctx, logging.Logger.With("procedure", procedure, "request_id", uuid.NewString()))
		ctx = logging.WithLogger(ctx, logger)

		logger.Debugf("STREAM %s", procedure)

		err := next(ctx, conn)
		if err != nil {
			logger.Errorf("STREAM %s FAILED: %s", procedure, failureDescription(err))
		}

		return err
	}
}

type validatable interface {
	Validate() error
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

type connectScopeInterceptor struct {
	dp *ioc.DependencyProvider
}

func (i connectScopeInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		scope := i.dp.NewScope()
		defer logging.CloseAndLog(ctx, scope, "dependency scope")

		return next(WithScope(ctx, scope), request)
	}
}

func (connectScopeInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i connectScopeInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		scope := i.dp.NewScope()
		defer logging.CloseAndLog(ctx, scope, "dependency scope")

		return next(WithScope(ctx, scope), conn)
	}
}
