package southbound

import (
	"beanstack/internal/controlplane/models"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveNameErrorAnswersAnUnresolvableNameAsNotFound(t *testing.T) {
	t.Parallel()

	cases := map[string]error{
		"a network the requesting instance is not on": models.ErrRequestingInstanceNotOnNetwork,
		"a name no instance has":                      models.ErrInstanceNameNotResolved,
	}

	for description, cause := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			mapped := resolveNameError(fmt.Errorf("resolving %q: %w", "web", cause))

			// assert
			var connectErr *connect.Error
			require.True(t, errors.As(mapped, &connectErr))
			assert.Equal(t, connect.CodeNotFound, connectErr.Code())
			assert.Equal(t, cause.Error(), connectErr.Message())
		})
	}
}

func TestResolveNameErrorLeavesAnyOtherErrorAsItIs(t *testing.T) {
	t.Parallel()

	// arrange
	cause := errors.New("loading the instance failed")

	// act
	mapped := resolveNameError(cause)

	// assert
	assert.Equal(t, cause, mapped)
}
