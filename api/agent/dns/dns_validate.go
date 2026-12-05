package dns

import (
	"beanstack/internal/shared/violations"
)

func (req *ResolveNameRequest) Validate() error {
	var v violations.List

	if req.GetInterfaceIndex() == 0 {
		v.Add("interface_index", "must not be zero")
	}

	if req.GetInstanceName() == "" {
		v.Add("instance_name", "must not be empty")
	}

	return v.Err()
}
