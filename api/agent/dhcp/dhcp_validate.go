package dhcp

import "beanstack/internal/shared/violations"

func validateInterface(interfaceIndex uint32, macAddress string) error {
	var v violations.List

	v.RequirePositive("interface_index", uint64(interfaceIndex))
	v.RequireMACAddress("mac_address", macAddress)

	return v.Err()
}

func (req *ResolveLeaseRequest) Validate() error {
	return validateInterface(req.GetInterfaceIndex(), req.GetMacAddress())
}

func (req *ResolveLease6Request) Validate() error {
	return validateInterface(req.GetInterfaceIndex(), req.GetMacAddress())
}

func (req *ResolveRouter6Request) Validate() error {
	return validateInterface(req.GetInterfaceIndex(), req.GetMacAddress())
}
