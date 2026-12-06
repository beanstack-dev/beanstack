package interceptors

import (
	"beanstack/internal/shared/logging"
	"beanstack/internal/shared/violations"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/The127/ioc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMain(m *testing.M) {
	logging.Init(false)
	os.Exit(m.Run())
}

type testRequest struct {
	name string
}

func (r *testRequest) Validate() error {
	var v violations.List

	if r.name == "" {
		v.Add("name", "must not be empty")
	}

	return v.Err()
}

func badRequestOf(t *testing.T, err *connect.Error) *errdetails.BadRequest {
	t.Helper()

	require.Len(t, err.Details(), 1)

	value, valueErr := err.Details()[0].Value()
	require.NoError(t, valueErr)

	badRequest, ok := value.(*errdetails.BadRequest)
	require.True(t, ok, "the detail is a %T, not a BadRequest", value)

	return badRequest
}

func TestConnectValidationErrorGivesInvalidArgumentWithTheFieldViolations(t *testing.T) {
	t.Parallel()

	// arrange
	var v violations.List
	v.Add("name", "must not be empty")
	v.Add("size", "must be a multiple of 4096")

	// act
	err := connectValidationError(v.Err())

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, err.Code())
	assert.Equal(t, "invalid request", err.Message())
	badRequest := badRequestOf(t, err)
	require.Len(t, badRequest.GetFieldViolations(), 2)
	assert.Equal(t, "name", badRequest.GetFieldViolations()[0].GetField())
	assert.Equal(t, "size", badRequest.GetFieldViolations()[1].GetField())
}

func TestConnectValidationErrorGivesInvalidArgumentForAnyOtherValidateError(t *testing.T) {
	t.Parallel()

	// act
	err := connectValidationError(errors.New("malformed"))

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, err.Code())
	assert.Empty(t, err.Details())
}

func TestValidationInterceptorRefusesAnInvalidRequestWithoutCallingTheHandler(t *testing.T) {
	t.Parallel()

	// arrange
	called := false
	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		called = true
		return nil, nil
	}
	unary := connectValidationInterceptor{}.WrapUnary(next)

	// act
	_, err := unary(context.Background(), connect.NewRequest(&testRequest{}))

	// assert
	assert.False(t, called)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestValidationInterceptorPassesAValidRequestToTheHandler(t *testing.T) {
	t.Parallel()

	// arrange
	called := false
	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		called = true
		return nil, nil
	}
	unary := connectValidationInterceptor{}.WrapUnary(next)

	// act
	_, err := unary(context.Background(), connect.NewRequest(&testRequest{name: "web"}))

	// assert
	assert.NoError(t, err)
	assert.True(t, called)
}

type streamOf struct {
	connect.StreamingHandlerConn

	messages []testRequest
}

func (s *streamOf) Receive(message any) error {
	if len(s.messages) == 0 {
		return io.EOF
	}

	*message.(*testRequest) = s.messages[0]
	s.messages = s.messages[1:]

	return nil
}

func TestValidationInterceptorValidatesEveryStreamedMessage(t *testing.T) {
	t.Parallel()

	// arrange
	var errs []error

	next := func(_ context.Context, conn connect.StreamingHandlerConn) error {
		for range 2 {
			var message testRequest

			errs = append(errs, conn.Receive(&message))
		}

		return nil
	}
	handler := connectValidationInterceptor{}.WrapStreamingHandler(next)
	stream := &streamOf{messages: []testRequest{{name: "web"}, {}}}

	// act
	err := handler(context.Background(), stream)

	// assert
	require.NoError(t, err)
	require.Len(t, errs, 2)
	assert.NoError(t, errs[0])
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(errs[1]))
}

func TestRecoverPanicGivesInternalWithoutThePanicMessage(t *testing.T) {
	t.Parallel()

	// act
	err := recoverPanic(context.Background(), connect.Spec{Procedure: "/test.Service/Call"}, nil, "secret detail")

	// assert
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	assert.NotContains(t, err.Error(), "secret detail")
}

func TestGrpcStatusInterceptorGivesAConnectErrorWithTheStatusCodeMessageAndDetails(t *testing.T) {
	t.Parallel()

	// arrange
	grpcStatus, err := status.New(codes.NotFound, "no lease").WithDetails(&errdetails.BadRequest{
		FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: "mac", Description: "unknown"}},
	})
	require.NoError(t, err)

	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		return nil, grpcStatus.Err()
	}
	unary := connectGrpcStatusInterceptor{}.WrapUnary(next)

	// act
	_, err = unary(context.Background(), connect.NewRequest(&testRequest{}))

	// assert
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodeNotFound, connectErr.Code())
	assert.Equal(t, "no lease", connectErr.Message())
	assert.Equal(t, "mac", badRequestOf(t, connectErr).GetFieldViolations()[0].GetField())
}

func TestGrpcStatusInterceptorKeepsTheCodeOfAWrappedStatus(t *testing.T) {
	t.Parallel()

	// arrange
	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		return nil, fmt.Errorf("claiming: %w", status.Error(codes.Aborted, "vip moved"))
	}
	unary := connectGrpcStatusInterceptor{}.WrapUnary(next)

	// act
	_, err := unary(context.Background(), connect.NewRequest(&testRequest{}))

	// assert
	assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
}

func TestGrpcStatusInterceptorLeavesOtherErrorsUnchanged(t *testing.T) {
	t.Parallel()

	cases := map[string]error{
		"a connect error": connect.NewError(connect.CodePermissionDenied, errors.New("not yours")),
		"a plain error":   errors.New("boom"),
		"no error":        nil,
	}

	for name, returned := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
				return nil, returned
			}
			unary := connectGrpcStatusInterceptor{}.WrapUnary(next)

			// act
			_, err := unary(context.Background(), connect.NewRequest(&testRequest{}))

			// assert
			assert.Equal(t, returned, err)
		})
	}
}

func TestGrpcStatusInterceptorTranslatesAStreamHandlersError(t *testing.T) {
	t.Parallel()

	// arrange
	next := func(context.Context, connect.StreamingHandlerConn) error {
		return status.Error(codes.FailedPrecondition, "still attached")
	}
	handler := connectGrpcStatusInterceptor{}.WrapStreamingHandler(next)

	// act
	err := handler(context.Background(), &streamOf{})

	// assert
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestScopeInterceptorGivesEachUnaryCallItsOwnScope(t *testing.T) {
	t.Parallel()

	// arrange
	root := ioc.NewDependencyCollection().BuildProvider()

	var scope *ioc.DependencyProvider

	next := func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
		scope = GetScope(ctx)
		return nil, nil
	}
	unary := connectScopeInterceptor{dp: root}.WrapUnary(next)

	// act
	_, err := unary(context.Background(), connect.NewRequest(&testRequest{}))

	// assert
	require.NoError(t, err)
	assert.NotNil(t, scope)
	assert.NotSame(t, root, scope)
}

func TestScopeInterceptorGivesEachStreamItsOwnScope(t *testing.T) {
	t.Parallel()

	// arrange
	root := ioc.NewDependencyCollection().BuildProvider()

	var scope *ioc.DependencyProvider

	next := func(ctx context.Context, _ connect.StreamingHandlerConn) error {
		scope = GetScope(ctx)
		return nil
	}
	handler := connectScopeInterceptor{dp: root}.WrapStreamingHandler(next)

	// act
	err := handler(context.Background(), &streamOf{})

	// assert
	require.NoError(t, err)
	assert.NotNil(t, scope)
	assert.NotSame(t, root, scope)
}
