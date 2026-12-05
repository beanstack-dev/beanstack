package clienterror

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func badRequest() *errdetails.BadRequest {
	return &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{
		{Field: "name", Description: "must not be empty"},
		{Field: "size", Description: "must be a multiple of 4096"},
	}}
}

func TestFieldViolationsReadsAGrpcStatus(t *testing.T) {
	t.Parallel()

	// arrange
	st, err := status.New(codes.InvalidArgument, "invalid request").WithDetails(badRequest())
	require.NoError(t, err)

	// act
	violations := FieldViolations(st.Err())

	// assert
	assert.Equal(t, []string{"name: must not be empty", "size: must be a multiple of 4096"}, violations)
}

func TestFieldViolationsReadsAConnectError(t *testing.T) {
	t.Parallel()

	// arrange
	connectErr := connect.NewError(connect.CodeInvalidArgument, errors.New("invalid request"))
	detail, err := connect.NewErrorDetail(badRequest())
	require.NoError(t, err)
	connectErr.AddDetail(detail)

	// act
	violations := FieldViolations(fmt.Errorf("creating volume: %w", connectErr))

	// assert
	assert.Equal(t, []string{"name: must not be empty", "size: must be a multiple of 4096"}, violations)
}

func TestFieldViolationsIsEmptyForAnErrorWithoutDetails(t *testing.T) {
	t.Parallel()

	// act
	violations := FieldViolations(errors.New("connection refused"))

	// assert
	assert.Empty(t, violations)
}
