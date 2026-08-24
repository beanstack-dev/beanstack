package northbound

import (
	"beanstack/internal/shared/interceptors"
	"net"
)

func (req *CreateNetworkRequest) Validate() error {
	var v interceptors.Violations

	if req.GetNatEnabled() {
		if req.GetSubnet() == "" {
			v.Add("subnet", "must not be empty when nat_enabled is true")
		} else if _, _, err := net.ParseCIDR(req.GetSubnet()); err != nil {
			v.Add("subnet", "must be a valid CIDR")
		}
	}

	return v.Err()
}
