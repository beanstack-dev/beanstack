package apierror

import (
	"beanstack/internal/storagemanager/models"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
)

func TestMapAnswersUnavailableWhenTheVolumeServiceIsNotRunning(t *testing.T) {
	t.Parallel()

	// arrange
	cause := fmt.Errorf("%w: calling volumeService.GetVolume", models.ErrVolumeServiceUnavailable)

	// act
	err := Map(cause)

	// assert
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	assert.EqualError(t, err, "unavailable: volume service unavailable")
}

func TestMapAnswersNotFoundForAVolumeThatIsNotThere(t *testing.T) {
	t.Parallel()

	// arrange
	cause := fmt.Errorf("%w: calling volumeService.GetVolume", models.ErrVolumeNotFound)

	// act
	err := Map(cause)

	// assert
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	assert.EqualError(t, err, "not_found: volume not found")
}

func TestMapHidesEveryOtherErrorBehindInternal(t *testing.T) {
	t.Parallel()

	// arrange
	cause := fmt.Errorf("calling volumeService.GetVolume: %w", connect.NewError(connect.CodeNotFound, errors.New("secret")))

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
