package instance

import (
	"beanstack/api/types"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatInstanceStatusNamesEveryKnownStatus(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status   types.InstanceStatus
		expected string
	}{
		"creating": {status: types.InstanceStatus_INSTANCE_STATUS_CREATING, expected: "Creating"},
		"stopped":  {status: types.InstanceStatus_INSTANCE_STATUS_STOPPED, expected: "Stopped"},
		"running":  {status: types.InstanceStatus_INSTANCE_STATUS_RUNNING, expected: "Running"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			formatted, err := FormatInstanceStatus(test.status)

			// assert
			require.NoError(t, err)
			assert.Equal(t, test.expected, formatted)
		})
	}
}

func TestFormatInstanceStatusRefusesAnUnsetOrUnknownStatus(t *testing.T) {
	t.Parallel()

	tests := map[string]types.InstanceStatus{
		"unspecified": types.InstanceStatus_INSTANCE_STATUS_UNSPECIFIED,
		"unknown":     types.InstanceStatus(99),
	}

	for name, status := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := FormatInstanceStatus(status)

			// assert
			assert.Error(t, err)
		})
	}
}
