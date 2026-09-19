package clientretry

import (
	"context"
	"math/rand/v2"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	abortedAttempts = 8
	abortedBaseWait = 50 * time.Millisecond
	abortedMaxWait  = 2 * time.Second
)

func AbortedInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		wait := abortedBaseWait

		for attempt := 1; ; attempt++ {
			err := invoker(ctx, method, req, reply, cc, opts...)
			if status.Code(err) != codes.Aborted || attempt == abortedAttempts {
				return err
			}

			jittered := wait/2 + rand.N(wait/2+1)

			select {
			case <-ctx.Done():
				return err
			case <-time.After(jittered):
			}

			wait = min(wait*2, abortedMaxWait)
		}
	}
}
