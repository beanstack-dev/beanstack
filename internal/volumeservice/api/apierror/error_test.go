package apierror

import (
	"beanstack/internal/volumeservice/models"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapAnswersADomainErrorWithItsCodeAndMessage(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		err  error
		code connect.Code
	}{
		"VolumeNotFound": {models.ErrVolumeNotFound, connect.CodeNotFound},
		"VolumeTaken":    {models.ErrVolumeTaken, connect.CodeAlreadyExists},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := Map(fmt.Errorf("handling %q: %w", "some-id", c.err))

			// assert
			var connectErr *connect.Error
			require.ErrorAs(t, err, &connectErr)
			assert.Equal(t, c.code, connectErr.Code())
			assert.Equal(t, c.err.Error(), connectErr.Message())
		})
	}
}

func TestMapHidesEveryOtherErrorBehindInternal(t *testing.T) {
	t.Parallel()

	// arrange
	cause := fmt.Errorf("removing /some/path: %w", connect.NewError(connect.CodeNotFound, errors.New("secret")))

	// act
	err := Map(cause)

	// assert
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	assert.EqualError(t, err, "internal: internal error")
}

func TestMapPassesOnAConnectErrorOfTheAPI(t *testing.T) {
	t.Parallel()

	// arrange
	refusal := connect.NewError(connect.CodeInvalidArgument, errors.New("no"))

	// act
	err := Map(refusal)

	// assert
	assert.Same(t, refusal, err)
}

func TestMapAnswersNothingForNoError(t *testing.T) {
	t.Parallel()

	// act
	err := Map(nil)

	// assert
	assert.NoError(t, err)
}
