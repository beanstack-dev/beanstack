package client

import (
	"beanstack/api/clienterror"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func AppendGrpcError(diags *diag.Diagnostics, summary string, err error) {
	violations := clienterror.FieldViolations(err)
	if len(violations) == 0 {
		diags.AddError(summary, err.Error())
		return
	}

	diags.AddError(summary, strings.Join(violations, "\n"))
}
