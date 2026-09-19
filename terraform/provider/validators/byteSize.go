package validators

import (
	"context"
	"fmt"

	"github.com/dustin/go-humanize"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type byteSizeValidator struct {
	fieldName string
}

func ByteSize() validator.String {
	return byteSizeValidator{}
}

func (v byteSizeValidator) Description(ctx context.Context) string {
	return "value must be a size"
}

func (v byteSizeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v byteSizeValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsUnknown() || request.ConfigValue.IsNull() {
		return
	}

	_, err := humanize.ParseBytes(request.ConfigValue.ValueString())
	if err != nil {
		response.Diagnostics.AddAttributeError(request.Path, "invalid size", fmt.Sprintf("failed to parse size %q: %s", request.ConfigValue.ValueString(), err))
	}
}
