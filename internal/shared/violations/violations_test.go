package violations

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrIsNilWithoutViolations(t *testing.T) {
	t.Parallel()

	// arrange
	var v List

	// act
	err := v.Err()

	// assert
	assert.NoError(t, err)
}

func TestErrCarriesTheFieldViolations(t *testing.T) {
	t.Parallel()

	// arrange
	var v List
	v.Add("name", "must not be empty")

	// act
	err := v.Err()

	// assert
	var violationsErr *Error
	require.ErrorAs(t, err, &violationsErr)
	assert.Equal(t, "invalid request: name: must not be empty", err.Error())
	require.Len(t, violationsErr.BadRequest().GetFieldViolations(), 1)
	assert.Equal(t, "name", violationsErr.BadRequest().GetFieldViolations()[0].GetField())
	assert.Equal(t, "must not be empty", violationsErr.BadRequest().GetFieldViolations()[0].GetDescription())
}
