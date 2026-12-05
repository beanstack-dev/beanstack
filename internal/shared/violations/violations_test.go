package violations

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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

func TestErrGivesGrpcInvalidArgumentWithTheFieldViolations(t *testing.T) {
	t.Parallel()

	// arrange
	var v List
	v.Add("name", "must not be empty")

	// act
	st, ok := status.FromError(v.Err())

	// assert
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArgument, st.Code())
	assert.Equal(t, "invalid request", st.Message())
	require.Len(t, st.Details(), 1)
	badRequest, isBadRequest := st.Details()[0].(*errdetails.BadRequest)
	require.True(t, isBadRequest)
	require.Len(t, badRequest.GetFieldViolations(), 1)
	assert.Equal(t, "name", badRequest.GetFieldViolations()[0].GetField())
	assert.Equal(t, "must not be empty", badRequest.GetFieldViolations()[0].GetDescription())
}
