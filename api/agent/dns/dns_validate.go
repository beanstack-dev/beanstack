package dns

import (
	"beanstack/internal/shared/interceptors"
)

func (req *ResolveNameRequest) Validate() error {
	var v interceptors.Violations

	if req.GetInterfaceIndex() == 0 {
		v.Add("interface_index", "must not be zero")
	}

	if req.GetInstanceName() == "" {
		v.Add("instance_name", "must not be empty")
	}

	return v.Err()
}
