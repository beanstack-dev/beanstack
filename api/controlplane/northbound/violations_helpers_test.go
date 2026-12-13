package northbound

import (
	"beanstack/internal/shared/violations"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func fieldViolations(t *testing.T, err error) map[string]string {
	t.Helper()

	var violationsErr *violations.Error
	require.True(t, errors.As(err, &violationsErr), "expected field violations, got %v", err)

	result := make(map[string]string)
	for _, violation := range violationsErr.BadRequest().GetFieldViolations() {
		result[violation.GetField()] = violation.GetDescription()
	}

	return result
}
