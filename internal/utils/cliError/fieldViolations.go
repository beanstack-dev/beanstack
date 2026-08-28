package cliError

import (
	"errors"
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"
)

type grpcStatusError interface {
	GRPCStatus() *status.Status
}

func FieldViolations(err error) []string {
	var statusError grpcStatusError
	if !errors.As(err, &statusError) {
		return nil
	}

	var violations []string

	for _, detail := range statusError.GRPCStatus().Details() {
		badRequest, ok := detail.(*errdetails.BadRequest)
		if !ok {
			continue
		}

		for _, violation := range badRequest.GetFieldViolations() {
			violations = append(violations, fmt.Sprintf("%s: %s", violation.GetField(), violation.GetDescription()))
		}
	}

	return violations
}
