package validators

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type ipv4AddressValidator struct{}

func Ipv4Address() validator.String {
	return ipv4AddressValidator{}
}

func (v ipv4AddressValidator) Description(ctx context.Context) string {
	return "value must be an IPv4 address"
}

func (v ipv4AddressValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ipv4AddressValidator) ValidateString(ctx context.Context, request validator.StringRequest, response *validator.StringResponse) {
	if request.ConfigValue.IsUnknown() || request.ConfigValue.IsNull() {
		return
	}

	address, err := netip.ParseAddr(request.ConfigValue.ValueString())
	if err != nil || !address.Is4() {
		response.Diagnostics.AddAttributeError(request.Path, "invalid ipv4 address", fmt.Sprintf("%q is not an IPv4 address", request.ConfigValue.ValueString()))
	}
}
