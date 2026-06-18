package validators

import (
	"context"
	"fmt"

	"github.com/hashicorp/go-uuid"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type uuidValidator struct{}

func Uuid() validator.String {
	return uuidValidator{}
}

func (v uuidValidator) Description(ctx context.Context) string {
	return "value must be a UUID / GUID"
}

func (v uuidValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v uuidValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsUnknown() || request.ConfigValue.IsNull() {
		return
	}

	_, err := uuid.ParseUUID(request.ConfigValue.ValueString())
	if err != nil {
		response.Diagnostics.AddAttributeError(request.Path, "invalid uuid", fmt.Sprintf("failed to parse %q as uuid: %s", request.ConfigValue.ValueString(), err))
	}
}
