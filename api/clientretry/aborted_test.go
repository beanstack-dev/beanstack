package clientretry

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var quick = backoff{attempts: 4, baseWait: time.Microsecond, maxWait: 4 * time.Microsecond}

func aborted() error {
	return connect.NewError(connect.CodeAborted, errors.New("contended"))
}

func TestRetryRepeatsAnAbortedCallUntilItSucceeds(t *testing.T) {
	t.Parallel()

	// arrange
	calls := 0
	call := func() error {
		calls++
		if calls < 3 {
			return aborted()
		}

		return nil
	}

	// act
	err := quick.retry(context.Background(), connectAborted, call)

	// assert
	assert.NoError(t, err)
	assert.Equal(t, 3, calls)
}

func TestRetryGivesUpAfterTheLastAttempt(t *testing.T) {
	t.Parallel()

	// arrange
	calls := 0
	call := func() error {
		calls++
		return aborted()
	}

	// act
	err := quick.retry(context.Background(), connectAborted, call)

	// assert
	assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	assert.Equal(t, quick.attempts, calls)
}

func TestRetryDoesNotRepeatAnyOtherError(t *testing.T) {
	t.Parallel()

	// arrange
	calls := 0
	call := func() error {
		calls++
		return connect.NewError(connect.CodeAlreadyExists, errors.New("taken"))
	}

	// act
	err := quick.retry(context.Background(), connectAborted, call)

	// assert
	assert.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(err))
	assert.Equal(t, 1, calls)
}

func TestRetryStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	// arrange
	slow := backoff{attempts: 8, baseWait: time.Hour, maxWait: time.Hour}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	call := func() error {
		calls++

		cancel()

		return aborted()
	}

	// act
	err := slow.retry(ctx, connectAborted, call)

	// assert
	assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	assert.Equal(t, 1, calls)
}

func TestAbortedConnectInterceptorReturnsTheResponseOfTheSuccessfulAttempt(t *testing.T) {
	t.Parallel()

	// arrange
	calls := 0
	want := connect.NewResponse(&struct{}{})
	next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		calls++
		if calls == 1 {
			return nil, aborted()
		}

		return want, nil
	}
	unary := abortedConnectInterceptor{backoff: quick}.WrapUnary(next)

	// act
	got, err := unary(context.Background(), connect.NewRequest(&struct{}{}))

	// assert
	require.NoError(t, err)
	assert.Same(t, want, got)
	assert.Equal(t, 2, calls)
}
