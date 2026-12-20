package apierror

import (
	"beanstack/internal/agent/models"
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
		"VMNotFound":                      {models.ErrVMNotFound, connect.CodeNotFound},
		"MicroVMNotFound":                 {models.ErrMicroVMNotFound, connect.CodeNotFound},
		"ContainerNotFound":               {models.ErrContainerNotFound, connect.CodeNotFound},
		"NetworkNotFound":                 {models.ErrNetworkNotFound, connect.CodeNotFound},
		"NetworkAdapterNotFound":          {models.ErrNetworkAdapterNotFound, connect.CodeNotFound},
		"VMIDTaken":                       {models.ErrVMIDTaken, connect.CodeAlreadyExists},
		"MicroVMIDTaken":                  {models.ErrMicroVMIDTaken, connect.CodeAlreadyExists},
		"ContainerIDTaken":                {models.ErrContainerIDTaken, connect.CodeAlreadyExists},
		"NetworkIDTaken":                  {models.ErrNetworkIDTaken, connect.CodeAlreadyExists},
		"NetworkAdapterIDTaken":           {models.ErrNetworkAdapterIDTaken, connect.CodeAlreadyExists},
		"NetworkAdapterKeyTaken":          {models.ErrNetworkAdapterKeyTaken, connect.CodeAlreadyExists},
		"NetworkListedTwice":              {models.ErrNetworkListedTwice, connect.CodeInvalidArgument},
		"ContainerUIDRangeBlockContended": {models.ErrContainerUIDRangeBlockContended, connect.CodeAborted},
		"VMInUse":                         {models.ErrVMInUse, connect.CodeFailedPrecondition},
		"MicroVMInUse":                    {models.ErrMicroVMInUse, connect.CodeFailedPrecondition},
		"ContainerInUse":                  {models.ErrContainerInUse, connect.CodeFailedPrecondition},
		"NetworkInUse":                    {models.ErrNetworkInUse, connect.CodeFailedPrecondition},
		"ConcurrentUpdate":                {models.ErrConcurrentUpdate, connect.CodeAborted},
		"ManagerUnavailable":              {models.ErrManagerUnavailable, connect.CodeUnavailable},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			mapped := Map(fmt.Errorf("handling %q: %w", "some-id", c.err))

			// assert
			var connectErr *connect.Error
			require.True(t, errors.As(mapped, &connectErr))
			assert.Equal(t, c.code, connectErr.Code())
			assert.Equal(t, c.err.Error(), connectErr.Message())
		})
	}
}

func TestMapAnswersAnErrorItDoesNotKnowAsInternal(t *testing.T) {
	t.Parallel()

	// arrange
	cause := errors.New(`UNIQUE constraint failed: vms.cpu_count in "INSERT INTO vms"`)

	// act
	mapped := Map(cause)

	// assert
	var connectErr *connect.Error
	require.True(t, errors.As(mapped, &connectErr))
	assert.Equal(t, connect.CodeInternal, connectErr.Code())
	assert.Equal(t, "internal error", connectErr.Message())
}

func TestMapPassesOnAConnectErrorTheHandlerReturnedItself(t *testing.T) {
	t.Parallel()

	// arrange
	handlerError := connect.NewError(connect.CodeUnimplemented, errors.New("modifying a vm is not supported yet"))

	// act
	mapped := Map(handlerError)

	// assert
	assert.Equal(t, handlerError, mapped)
}

func TestMapAnswersAWrappedConnectErrorFromAnotherServiceAsInternal(t *testing.T) {
	t.Parallel()

	// arrange
	managerError := fmt.Errorf("calling qemu manager: %w", connect.NewError(connect.CodeNotFound, errors.New("vm not found")))

	// act
	mapped := Map(managerError)

	// assert
	var connectErr *connect.Error
	require.True(t, errors.As(mapped, &connectErr))
	assert.Equal(t, connect.CodeInternal, connectErr.Code())
	assert.Equal(t, "internal error", connectErr.Message())
}

func TestMapAnswersNoErrorWithNoError(t *testing.T) {
	t.Parallel()

	// act
	mapped := Map(nil)

	// assert
	assert.NoError(t, mapped)
}
