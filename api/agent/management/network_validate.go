package management

import (
	"beanstack/api/types"
	"beanstack/internal/shared/violations"
)

func (req *UpdateNetworkRequest) Validate() error {
	var v violations.List

	v.RequireUUID("network_id", req.GetNetworkId())
	v.RequireSpecifiedEnum("dns_mode", int32(req.GetDnsMode()), types.DnsMode_name)
	v.RequireIPAddresses("dns_nameservers", req.GetDnsNameservers())

	return v.Err()
}

func (req *UpdateAdapterRequest) Validate() error {
	var v violations.List

	v.RequireUUID("adapter_id", req.GetAdapterId())
	v.RequireIPAddresses("fixed_addresses", req.GetFixedAddresses())
	v.RequireIPAddresses("floating_addresses", req.GetFloatingAddresses())

	return v.Err()
}
