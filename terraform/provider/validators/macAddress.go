package validators

import (
	"context"
	"net"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type macAddressValidator struct{}

func MacAddress() validator.String {
	return macAddressValidator{}
}

func (v macAddressValidator) Description(ctx context.Context) string {
	return "value must be a MAC address"
}

func (v macAddressValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v macAddressValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsUnknown() || request.ConfigValue.IsNull() {
		return
	}

	_, err := net.ParseMAC(request.ConfigValue.ValueString())
	if err != nil {
		response.Diagnostics.AddAttributeError(request.Path, "invalid MAC", err.Error())
	}
}
