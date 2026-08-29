package client

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"
)

type grpcStatusError interface {
	GRPCStatus() *status.Status
}

func AppendGrpcError(diags *diag.Diagnostics, summary string, err error) {
	violations := fieldViolations(err)
	if len(violations) == 0 {
		diags.AddError(summary, err.Error())
		return
	}

	diags.AddError(summary, strings.Join(violations, "\n"))
}

func fieldViolations(err error) []string {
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
