package clienterror

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
)

func FieldViolations(err error) []string {
	var violations []string

	for _, badRequest := range badRequests(err) {
		for _, violation := range badRequest.GetFieldViolations() {
			violations = append(violations, fmt.Sprintf("%s: %s", violation.GetField(), violation.GetDescription()))
		}
	}

	return violations
}

func badRequests(err error) []*errdetails.BadRequest {
	var connectErr *connect.Error
	if errors.As(err, &connectErr) {
		return connectBadRequests(connectErr)
	}

	return nil
}

func connectBadRequests(err *connect.Error) []*errdetails.BadRequest {
	var result []*errdetails.BadRequest

	for _, detail := range err.Details() {
		value, valueErr := detail.Value()
		if valueErr != nil {
			continue
		}

		badRequest, ok := value.(*errdetails.BadRequest)
		if ok {
			result = append(result, badRequest)
		}
	}

	return result
}
