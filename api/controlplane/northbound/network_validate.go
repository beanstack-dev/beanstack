package northbound

import (
	"beanstack/internal/shared/interceptors"
	"net"
)

func (req *CreateNetworkRequest) Validate() error {
	var v interceptors.Violations

	if _, ok := IpamMode_name[int32(req.GetIpamMode())]; !ok {
		v.Add("ipam_mode", "must be a known ipam mode")
	}

	if req.GetSubnet() == "" {
		if req.GetNatEnabled() {
			v.Add("subnet", "must not be empty when nat_enabled is true")
		}
		if req.GetIpamMode() == IpamMode_IpamAuto {
			v.Add("subnet", "must not be empty when ipam_mode is IpamAuto")
		}
	} else if _, _, err := net.ParseCIDR(req.GetSubnet()); err != nil {
		v.Add("subnet", "must be a valid CIDR")
	}

	return v.Err()
}
