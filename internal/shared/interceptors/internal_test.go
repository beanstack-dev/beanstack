package interceptors

import (
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInternalErrorHidesItsCauseFromTheClient(t *testing.T) {
	t.Parallel()

	// arrange
	cause := errors.New(`UNIQUE constraint failed in "INSERT INTO pools"`)

	// act
	err := InternalError(cause)

	// assert
	var connectErr *connect.Error
	require.True(t, errors.As(err, &connectErr))
	assert.Equal(t, connect.CodeInternal, connectErr.Code())
	assert.Equal(t, "internal error", connectErr.Message())
	assert.ErrorIs(t, err, cause)
}

func TestFailureDescriptionNamesTheCauseOfAnInternalError(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		err         error
		description string
	}{
		"an internal error":       {InternalError(errors.New("disk on fire")), "internal: internal error: disk on fire"},
		"any other connect error": {connect.NewError(connect.CodeNotFound, errors.New("pool not found")), "not_found: pool not found"},
		"a plain error":           {errors.New("boom"), "boom"},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			result := failureDescription(c.err)

			// assert
			assert.Equal(t, c.description, result)
		})
	}
}
