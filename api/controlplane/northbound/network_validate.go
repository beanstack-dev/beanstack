package northbound

import (
	"beanstack/api/types"
	"beanstack/internal/shared/interceptors"
	"fmt"
	"net"
	"net/netip"

	"github.com/google/uuid"
)

func (req *ModifyNetworkRequest) Validate() error {
	var v interceptors.Violations

	if req.Name == nil && req.GetDns() == nil {
		v.Add("name", "at least one of name or dns must be set")
	}

	if req.Name != nil {
		if *req.Name == "" {
			v.Add("name", "must not be empty")
		} else if _, err := uuid.Parse(*req.Name); err == nil {
			v.Add("name", "must not be a uuid")
		}
	}

	if dns := req.GetDns(); dns != nil {
		if _, ok := types.DnsMode_name[int32(dns.GetDnsMode())]; !ok {
			v.Add("dns.dns_mode", "must be a known dns mode")
		}

		if dns.GetDnsMode() == types.DnsMode_DnsCustom {
			if len(dns.GetDnsNameservers()) == 0 {
				v.Add("dns.dns_nameservers", "must not be empty when dns_mode is DnsCustom")
			}
		} else if len(dns.GetDnsNameservers()) > 0 {
			v.Add("dns.dns_nameservers", "must be empty unless dns_mode is DnsCustom")
		}

		seenNameservers := make(map[string]bool, len(dns.GetDnsNameservers()))
		for i, nameserver := range dns.GetDnsNameservers() {
			field := fmt.Sprintf("dns.dns_nameservers[%d]", i)

			address, err := netip.ParseAddr(nameserver)
			if err != nil || !address.Is4() {
				v.Add(field, "must be a valid IPv4 address")
				continue
			}

			if seenNameservers[nameserver] {
				v.Add(field, fmt.Sprintf("duplicate nameserver %q", nameserver))
			}
			seenNameservers[nameserver] = true
		}
	}

	return v.Err()
}

func (req *CreateNetworkRequest) Validate() error {
	var v interceptors.Violations

	if _, ok := types.IpamMode_name[int32(req.GetIpamMode())]; !ok {
		v.Add("ipam_mode", "must be a known ipam mode")
	}

	switch transport := req.GetTransport().(type) {
	case *CreateNetworkRequest_Vlan:
		vlanId := transport.Vlan.GetVlanId()
		if vlanId < 1 || vlanId > 4094 {
			v.Add("transport.vlan.vlan_id", "must be between 1 and 4094")
		}

	case *CreateNetworkRequest_Vxlan:

	case *CreateNetworkRequest_Local:

	case nil:
		v.Add("transport", "must be specified")

	default:
		v.Add("transport", "must be a known transport")
	}

	if _, ok := types.DnsMode_name[int32(req.GetDnsMode())]; !ok {
		v.Add("dns_mode", "must be a known dns mode")
	}

	if req.GetDnsMode() == types.DnsMode_DnsCustom {
		if len(req.GetDnsNameservers()) == 0 {
			v.Add("dns_nameservers", "must not be empty when dns_mode is DnsCustom")
		}
		if req.GetSubnet() == "" {
			v.Add("dns_mode", "must not be DnsCustom when subnet is empty, nameservers are delivered via dhcp which needs a subnet")
		}
	} else if len(req.GetDnsNameservers()) > 0 {
		v.Add("dns_nameservers", "must be empty unless dns_mode is DnsCustom")
	}

	seenNameservers := make(map[string]bool, len(req.GetDnsNameservers()))
	for i, nameserver := range req.GetDnsNameservers() {
		field := fmt.Sprintf("dns_nameservers[%d]", i)

		address, err := netip.ParseAddr(nameserver)
		if err != nil || !address.Is4() {
			v.Add(field, "must be a valid IPv4 address")
			continue
		}

		if seenNameservers[nameserver] {
			v.Add(field, fmt.Sprintf("duplicate nameserver %q", nameserver))
		}
		seenNameservers[nameserver] = true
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
		if req.GetDnsMode() != types.DnsMode_DnsDefault {
			v.Add("dns_mode", "must be DnsDefault when ipam_mode is IpamUnmanaged, beanstack owns no addressing on an unmanaged network")
		}
	}

	return v.Err()
}
