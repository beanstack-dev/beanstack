package metadata

import (
	"beanstack/internal/shared/violations"
)

func (req *ClaimVipRequest) Validate() error {
	var v violations.List

	if req.GetInterfaceIndex() == 0 {
		v.Add("interface_index", "must not be zero")
	}

	if req.GetSerialNumber() == "" {
		v.Add("serial_number", "must not be empty")
	}

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
