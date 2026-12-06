package clientretry

import (
	"context"
	"math/rand/v2"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type backoff struct {
	attempts int
	baseWait time.Duration
	maxWait  time.Duration
}

var abortedBackoff = backoff{
	attempts: 8,
	baseWait: 50 * time.Millisecond,
	maxWait:  2 * time.Second,
}

func (b backoff) retry(ctx context.Context, isAborted func(error) bool, call func() error) error {
	wait := b.baseWait

	for attempt := 1; ; attempt++ {
		err := call()
		if !isAborted(err) || attempt == b.attempts {
			return err
		}

		jittered := wait/2 + rand.N(wait/2+1) //nolint:gosec // Retry jitter needs spread, not unpredictability.

		select {
		case <-ctx.Done():
			return err
		case <-time.After(jittered):
		}

		wait = min(wait*2, b.maxWait)
	}
}

func grpcAborted(err error) bool {
	return status.Code(err) == codes.Aborted
}

func connectAborted(err error) bool {
	return connect.CodeOf(err) == connect.CodeAborted
}

func AbortedInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return abortedBackoff.retry(ctx, grpcAborted, func() error {
			return invoker(ctx, method, req, reply, cc, opts...)
		})
	}
}

func AbortedConnectInterceptor() connect.Interceptor {
	return abortedConnectInterceptor{backoff: abortedBackoff}
}

type abortedConnectInterceptor struct {
	backoff backoff
}

func (i abortedConnectInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		var response connect.AnyResponse

		err := i.backoff.retry(ctx, connectAborted, func() error {
			var callErr error

			response, callErr = next(ctx, request)

			return callErr
		})

		return response, err
	}
}

func (abortedConnectInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (abortedConnectInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}
