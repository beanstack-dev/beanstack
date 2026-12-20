package metadata

import "beanstack/internal/shared/violations"

func validateIdentity(interfaceIndex uint32, serialNumber string) error {
	var v violations.List

	v.RequirePositive("interface_index", uint64(interfaceIndex))
	v.RequireNotEmpty("serial_number", serialNumber)

	return v.Err()
}

func (req *GetMetadataRequest) Validate() error {
	return validateIdentity(req.GetInterfaceIndex(), req.GetSerialNumber())
}

func (req *ResolveInstanceRequest) Validate() error {
	return validateIdentity(req.GetInterfaceIndex(), req.GetSerialNumber())
}
