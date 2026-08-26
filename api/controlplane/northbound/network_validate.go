package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"net"
)

func (req *CreateNetworkRequest) Validate() error {
	var v interceptors.Violations

	if _, ok := types.IpamMode_name[int32(req.GetIpamMode())]; !ok {
		v.Add("ipam_mode", "must be a known ipam mode")
	}

	if req.GetSubnet() == "" {
		if req.GetNatEnabled() {
			v.Add("subnet", "must not be empty when nat_enabled is true")
		}
		if req.GetIpamMode() == types.IpamMode_IpamAuto {
			v.Add("subnet", "must not be empty when ipam_mode is IpamAuto")
		}
	} else if _, _, err := net.ParseCIDR(req.GetSubnet()); err != nil {
		v.Add("subnet", "must be a valid CIDR")
	}

	if req.GetIpamMode() == types.IpamMode_IpamUnmanaged {
		if req.GetSubnet() != "" {
			v.Add("subnet", "must be empty when ipam_mode is IpamUnmanaged")
		}
		if req.GetNatEnabled() {
			v.Add("nat_enabled", "must be false when ipam_mode is IpamUnmanaged")
		}
	}

	return v.Err()
}
